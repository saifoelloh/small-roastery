package payment_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
	"smallroastery/internal/orders"
	"smallroastery/internal/payment"
	"smallroastery/internal/testutil"
)

// base is subtotal 100000 + shipping 10000 (testutil.OrderParams), written out so assertions do not reuse the code under test.
const base int64 = 110000

// t0 is 2026-12-22 10:00 in Jakarta.
var t0 = time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)

var defaultCfg = payment.Config{Primary: payment.Range{Min: 101, Max: 999}, Extended: payment.Range{Min: 1001, Max: 1999}}

type env struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	seq  int
	mu   sync.Mutex
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return &env{t: t, ctx: context.Background(), pool: testutil.NewMigratedDB(t)}
}

func (e *env) number() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.seq++
	return "RST-261222-" + string(orders.NumberAlphabet[e.seq/32%32]) + string(orders.NumberAlphabet[e.seq%32]) + "22"
}

// insertFn inserts one order for the allocator; it counts calls and records the codes tried.
func (e *env) insertFn(tried *[]int) payment.InsertFunc {
	return func(ctx context.Context, tx pgx.Tx, code int, amount int64) error {
		if tried != nil {
			*tried = append(*tried, code)
		}
		p := testutil.OrderParams(e.number(), code)
		p.TransferAmountIdr = amount
		p.SubtotalIdr = amount - int64(code) - p.ShippingCostIdr
		_, err := dbgen.New(tx).InsertOrder(ctx, p)
		return err
	}
}

// occupy inserts active (AWAITING_PAYMENT) orders holding base+code for every code in [lo, hi].
func (e *env) occupy(lo, hi int) {
	e.t.Helper()
	_, err := e.pool.Exec(e.ctx, `
INSERT INTO orders (order_number, tracking_token, status, customer_name, email, email_normalized, phone_e164, address,
    destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr,
    total_weight_g, shipping_snapshot, cap_date, expires_at, idempotency_key, courier_class, est_ship_date)
SELECT 'FILL-' || g, lpad(g::text, 43, 'f'), 'AWAITING_PAYMENT', 'x', 'x@x.id', 'x@x.id', '628111111111', 'a', 'a', '1',
    100000, 0, 10000, g, 110000 + g, 1, '{}', DATE '2026-12-22', now() + interval '1 day', 'fill-' || g, 'REGULAR', DATE '2026-12-23'
FROM generate_series($1::int, $2::int) g`, lo, hi)
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) begin() pgx.Tx {
	e.t.Helper()
	tx, err := e.pool.Begin(e.ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	return tx
}

// scripted returns an Intn that yields the given values in order and records its arguments.
func scripted(args *[]int, vals ...int) func(int) int {
	return func(n int) int {
		*args = append(*args, n)
		v := vals[0]
		vals = vals[1:]
		return v
	}
}

func TestAllocateAddsCodeToBaseAndStaysInRange(t *testing.T) { // PAY-01
	e := newEnv(t)
	tx := e.begin()
	for i := range 150 {
		b := base + int64(i)*37
		var tried []int
		a, err := payment.AllocateUniqueCode(e.ctx, tx, b, defaultCfg, e.insertFn(&tried))
		if err != nil {
			t.Fatal(err)
		}
		if a.Amount != b+int64(a.Code) {
			t.Fatalf("amount %d != base %d + code %d", a.Amount, b, a.Code)
		}
		if a.Code < 101 || a.Code > 999 || a.Extended {
			t.Fatalf("code %d outside 101..999 (extended=%v)", a.Code, a.Extended)
		}
		if a.Attempts < 1 || len(tried) != a.Attempts || tried[len(tried)-1] != a.Code {
			t.Fatalf("attempts=%d tried=%v code=%d", a.Attempts, tried, a.Code)
		}
	}
	var stored int
	if err := tx.QueryRow(e.ctx, `SELECT count(*) FROM orders WHERE transfer_amount_idr = subtotal_idr - discount_idr + shipping_cost_idr + unique_code`).Scan(&stored); err != nil || stored != 150 {
		t.Fatalf("persisted consistent orders = %d (%v), want 150", stored, err)
	}
}

func TestAllocateMapsRandomIndexIntoRange(t *testing.T) { // PAY-01
	e := newEnv(t)
	cases := []struct {
		idx  int
		want int
	}{{0, 101}, {1, 102}, {898, 999}}
	for _, c := range cases {
		tx := e.begin()
		var args []int
		cfg := defaultCfg
		cfg.Intn = scripted(&args, c.idx)
		a, err := payment.AllocateUniqueCode(e.ctx, tx, base, cfg, e.insertFn(nil))
		if err != nil {
			t.Fatal(err)
		}
		if a.Code != c.want || !slices.Equal(args, []int{899}) {
			t.Fatalf("idx %d: code %d (want %d), Intn args %v (want [899])", c.idx, a.Code, c.want, args)
		}
		_ = tx.Rollback(e.ctx)
	}
}

func TestAllocateParallelIdenticalOrdersGetDistinctAmounts(t *testing.T) { // PAY-02, PAY-16, E-02, E-14
	e := newEnv(t)
	gen := orders.NewNumberGenerator("RST", clock.NewFake(t0))
	const n = 50
	var wg sync.WaitGroup
	amounts := make([]int64, n)
	codes := make([]int, n)
	errs := make([]error, n)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			tx, err := e.pool.Begin(e.ctx)
			if err != nil {
				errs[i] = err
				return
			}
			defer tx.Rollback(e.ctx) //nolint:errcheck
			a, err := payment.AllocateUniqueCode(e.ctx, tx, base, defaultCfg, func(ctx context.Context, tx pgx.Tx, code int, amount int64) error {
				_, err := orders.InsertWithUniqueNumber(ctx, tx, gen, func(ctx context.Context, tx pgx.Tx, number string) error {
					p := testutil.OrderParams(number, code)
					p.TransferAmountIdr = amount
					_, err := dbgen.New(tx).InsertOrder(ctx, p)
					return err
				})
				return err
			})
			if err != nil {
				errs[i] = err
				return
			}
			amounts[i], codes[i] = a.Amount, a.Code
			errs[i] = tx.Commit(e.ctx)
		}()
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("order %d: %v", i, err)
		}
	}
	seen := map[int64]bool{}
	for i, a := range amounts {
		if seen[a] {
			t.Fatalf("amount %d allocated twice", a)
		}
		seen[a] = true
		if a != 110000+int64(codes[i]) || codes[i] < 101 || codes[i] > 999 {
			t.Fatalf("order %d: amount %d code %d", i, a, codes[i])
		}
	}
	var rows, distinct int
	if err := e.pool.QueryRow(e.ctx, `SELECT count(*), count(DISTINCT transfer_amount_idr) FROM orders WHERE status = 'AWAITING_PAYMENT'`).Scan(&rows, &distinct); err != nil {
		t.Fatal(err)
	}
	if rows != 50 || distinct != 50 {
		t.Fatalf("stored rows=%d distinct amounts=%d, want 50 and 50", rows, distinct)
	}
}

func TestAllocateRetriesWithinSameTransactionAfterCollision(t *testing.T) { // PAY-01, PAY-02
	e := newEnv(t)
	e.occupy(101, 101)
	tx := e.begin()
	var args []int
	var tried []int
	cfg := payment.Config{Primary: payment.Range{Min: 101, Max: 105}, Intn: scripted(&args, 0, 0, 2)}
	a, err := payment.AllocateUniqueCode(e.ctx, tx, base, cfg, e.insertFn(&tried))
	if err != nil {
		t.Fatal(err)
	}
	if a.Code != 103 || a.Attempts != 3 || !slices.Equal(tried, []int{101, 101, 103}) || !slices.Equal(args, []int{5, 5, 5}) {
		t.Fatalf("alloc=%+v tried=%v intn args=%v", a, tried, args)
	}
	var n int
	if err := tx.QueryRow(e.ctx, `SELECT count(*) FROM orders`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("rows = %d (%v), want the filler plus exactly one new order", n, err)
	}
}

func TestAllocateExtendsRangeWhenPrimaryIsFull(t *testing.T) { // PAY-03
	e := newEnv(t)
	e.occupy(101, 999)
	tx := e.begin()
	var tried []int
	a, err := payment.AllocateUniqueCode(e.ctx, tx, base, defaultCfg, e.insertFn(&tried))
	if err != nil {
		t.Fatal(err)
	}
	if !a.Extended || a.Code < 1001 || a.Code > 1999 || a.Amount != 110000+int64(a.Code) {
		t.Fatalf("alloc = %+v, want extended code in 1001..1999", a)
	}
	if a.Attempts != 21 || len(tried) != 21 {
		t.Fatalf("attempts = %d (tried %d), want 20 failed primary attempts then 1 extended", a.Attempts, len(tried))
	}
	for _, c := range tried[:20] {
		if c < 101 || c > 999 {
			t.Fatalf("primary phase tried %d", c)
		}
	}
}

func TestAllocateDoesNotExtendWhilePrimaryHasFreeCodes(t *testing.T) { // PAY-03
	e := newEnv(t)
	e.occupy(101, 102)
	tx := e.begin()
	cfg := payment.Config{Primary: payment.Range{Min: 101, Max: 103}, Extended: payment.Range{Min: 201, Max: 205}}
	var tried []int
	var args []int
	cfg.Intn = scripted(&args, 0, 1, 2)
	a, err := payment.AllocateUniqueCode(e.ctx, tx, base, cfg, e.insertFn(&tried))
	if err != nil || a.Extended || a.Code != 103 || a.Attempts != 3 {
		t.Fatalf("alloc=%+v err=%v: free primary code must be used without extending", a, err)
	}
}

func TestAllocateRejectsWhenBothRangesAreFull(t *testing.T) { // PAY-03, PAY-01
	e := newEnv(t)
	e.occupy(101, 103)
	e.occupy(201, 202)
	tx := e.begin()
	cfg := payment.Config{Primary: payment.Range{Min: 101, Max: 103}, Extended: payment.Range{Min: 201, Max: 202}}
	var tried []int
	_, err := payment.AllocateUniqueCode(e.ctx, tx, base, cfg, e.insertFn(&tried))
	if !errors.Is(err, payment.ErrExhausted) {
		t.Fatalf("err = %v, want ErrExhausted", err)
	}
	if len(tried) != 40 {
		t.Fatalf("tried %d codes, want 20 primary + 20 extended", len(tried))
	}
	var n int
	if err := tx.QueryRow(e.ctx, `SELECT count(*) FROM orders`).Scan(&n); err != nil || n != 5 {
		t.Fatalf("orders = %d (%v), want only the 5 fillers and a usable tx", n, err)
	}
}

func TestAllocateWithoutExtendedRangeStopsAfterTwentyAttempts(t *testing.T) { // PAY-03
	e := newEnv(t)
	e.occupy(101, 103)
	tx := e.begin()
	cfg := payment.Config{Primary: payment.Range{Min: 101, Max: 103}}
	var tried []int
	_, err := payment.AllocateUniqueCode(e.ctx, tx, base, cfg, e.insertFn(&tried))
	if !errors.Is(err, payment.ErrExhausted) || len(tried) != 20 {
		t.Fatalf("err=%v tried=%d, want ErrExhausted after exactly 20", err, len(tried))
	}
}

func TestAllocateCustomAttemptLimit(t *testing.T) { // PAY-03
	e := newEnv(t)
	e.occupy(101, 103)
	tx := e.begin()
	cfg := payment.Config{Primary: payment.Range{Min: 101, Max: 103}, Attempts: 7}
	var tried []int
	if _, err := payment.AllocateUniqueCode(e.ctx, tx, base, cfg, e.insertFn(&tried)); !errors.Is(err, payment.ErrExhausted) || len(tried) != 7 {
		t.Fatalf("err=%v tried=%d, want 7", err, len(tried))
	}
}

func TestAllocateReusesCodeAfterPaidOrExpired(t *testing.T) { // PAY-04
	cfg := payment.Config{Primary: payment.Range{Min: 101, Max: 101}}
	for _, c := range []struct {
		status string
		free   bool
	}{{"PAID", true}, {"EXPIRED", true}, {"AWAITING_PAYMENT", false}, {"PAYMENT_REVIEW", false}} {
		e2 := newEnv(t)
		e2.occupy(101, 101)
		if _, err := e2.pool.Exec(e2.ctx, `UPDATE orders SET status = $1, paid_at = CASE WHEN $1 = 'PAID' THEN now() END`, c.status); err != nil {
			t.Fatal(err)
		}
		tx := e2.begin()
		_, err := payment.AllocateUniqueCode(e2.ctx, tx, base, cfg, e2.insertFn(nil))
		if c.free && err != nil {
			t.Errorf("%s order still blocks code 101: %v", c.status, err)
		}
		if !c.free && !errors.Is(err, payment.ErrExhausted) {
			t.Errorf("%s order does not block code 101: err=%v", c.status, err)
		}
	}
}

func TestAllocateOnlyOneOfThreeWinsTwoCodes(t *testing.T) { // PAY-02, PAY-03
	e := newEnv(t)
	cfg := payment.Config{Primary: payment.Range{Min: 101, Max: 102}}
	const n = 3
	var wg sync.WaitGroup
	codes := make([]int, n)
	errs := make([]error, n)
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			tx, err := e.pool.Begin(e.ctx)
			if err != nil {
				errs[i] = err
				return
			}
			defer tx.Rollback(e.ctx) //nolint:errcheck
			a, err := payment.AllocateUniqueCode(e.ctx, tx, base, cfg, e.insertFn(nil))
			if err != nil {
				errs[i] = err
				return
			}
			codes[i] = a.Code
			errs[i] = tx.Commit(e.ctx)
		}()
	}
	close(start)
	wg.Wait()
	var won []int
	exhausted := 0
	for i, err := range errs {
		switch {
		case err == nil:
			won = append(won, codes[i])
		case errors.Is(err, payment.ErrExhausted):
			exhausted++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	slices.Sort(won)
	if !slices.Equal(won, []int{101, 102}) || exhausted != 1 {
		t.Fatalf("won %v, exhausted %d; want codes [101 102] and exactly one rejection", won, exhausted)
	}
}

func TestAllocateStopsOnNonAmountErrors(t *testing.T) { // PAY-02
	e := newEnv(t)
	tx := e.begin()
	calls := 0
	boom := errors.New("boom")
	_, err := payment.AllocateUniqueCode(e.ctx, tx, base, defaultCfg, func(context.Context, pgx.Tx, int, int64) error {
		calls++
		return boom
	})
	if !errors.Is(err, boom) || errors.Is(err, payment.ErrExhausted) || calls != 1 {
		t.Fatalf("err=%v calls=%d, want the original error after one call", err, calls)
	}

	// a different unique violation (same order_number) must not be mistaken for an amount collision
	e.occupy(101, 101)
	calls = 0
	_, err = payment.AllocateUniqueCode(e.ctx, tx, base, defaultCfg, func(ctx context.Context, tx pgx.Tx, code int, amount int64) error {
		calls++
		p := testutil.OrderParams("FILL-101", code)
		p.TransferAmountIdr = amount
		_, err := dbgen.New(tx).InsertOrder(ctx, p)
		return err
	})
	if err == nil || errors.Is(err, payment.ErrExhausted) || calls != 1 {
		t.Fatalf("err=%v calls=%d, want the order_number violation after one call", err, calls)
	}
	if err := tx.QueryRow(e.ctx, `SELECT 1`).Scan(new(int)); err != nil {
		t.Fatalf("tx unusable after error: %v", err)
	}
}

func TestAllocateValidatesInput(t *testing.T) { // PAY-01
	e := newEnv(t)
	tx := e.begin()
	calls := 0
	ins := func(context.Context, pgx.Tx, int, int64) error { calls++; return nil }
	bad := []struct {
		name string
		base int64
		cfg  payment.Config
	}{
		{"negative base", -1, defaultCfg},
		{"empty primary range", base, payment.Config{Primary: payment.Range{Min: 5, Max: 4}}},
		{"zero code", base, payment.Config{Primary: payment.Range{Min: 0, Max: 9}}},
	}
	for _, c := range bad {
		if _, err := payment.AllocateUniqueCode(e.ctx, tx, c.base, c.cfg, ins); err == nil || errors.Is(err, payment.ErrExhausted) {
			t.Errorf("%s: err = %v, want a validation error", c.name, err)
		}
	}
	if calls != 0 {
		t.Fatalf("insert called %d times for invalid input", calls)
	}
	if _, err := payment.AllocateUniqueCode(e.ctx, tx, 0, payment.Config{Primary: payment.Range{Min: 101, Max: 101}}, ins); err != nil {
		t.Fatalf("base 0 with a valid range must work: %v", err)
	}
	if a, err := payment.AllocateUniqueCode(e.ctx, tx, 0, payment.Config{Primary: payment.Range{Min: 1, Max: 1}}, ins); err != nil || a.Code != 1 {
		t.Fatalf("Min 1 is the lowest valid code: %+v, %v", a, err)
	}
}

func TestAllocateHonoursCancelledContext(t *testing.T) { // PAY-01
	e := newEnv(t)
	tx := e.begin()
	ctx, cancel := context.WithCancel(e.ctx)
	cancel()
	calls := 0
	_, err := payment.AllocateUniqueCode(ctx, tx, base, defaultCfg, func(context.Context, pgx.Tx, int, int64) error { calls++; return nil })
	if !errors.Is(err, context.Canceled) || calls != 0 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
}
