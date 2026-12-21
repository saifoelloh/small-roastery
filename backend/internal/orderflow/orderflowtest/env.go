// Package orderflowtest builds a real-Postgres environment for order life cycle tests: checkout, inventory,
// discount and orderflow wired on one migrated database with a fake clock and fake providers.
package orderflowtest

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/captcha"
	"smallroastery/internal/checkout"
	"smallroastery/internal/clock"
	"smallroastery/internal/discount"
	"smallroastery/internal/inventory"
	"smallroastery/internal/notify"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orders"
	"smallroastery/internal/pricing"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
	"smallroastery/internal/testutil"
)

// T0 is Tuesday 2026-12-22 10:00 in Jakarta.
var T0 = time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)

// Mail records every notification and can be told to fail.
type Mail struct {
	mu   sync.Mutex
	got  map[string][]notify.OrderEmailData
	fail error
}

func (m *Mail) record(kind string, d notify.OrderEmailData) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.got == nil {
		m.got = map[string][]notify.OrderEmailData{}
	}
	m.got[kind] = append(m.got[kind], d)
	return m.fail
}

// Of returns what was sent of one kind: "created", "alert_new", "payment", "shipped", "expired", "alert_claim".
func (m *Mail) Of(kind string) []notify.OrderEmailData {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]notify.OrderEmailData(nil), m.got[kind]...)
}

func (m *Mail) SetFail(err error) { m.mu.Lock(); m.fail = err; m.mu.Unlock() }

func (m *Mail) SendOrderCreated(_ context.Context, d notify.OrderEmailData) error {
	return m.record("created", d)
}
func (m *Mail) AlertNewOrder(_ context.Context, d notify.OrderEmailData) error {
	return m.record("alert_new", d)
}
func (m *Mail) SendPaymentReceived(_ context.Context, d notify.OrderEmailData) error {
	return m.record("payment", d)
}
func (m *Mail) SendShipped(_ context.Context, d notify.OrderEmailData) error {
	return m.record("shipped", d)
}
func (m *Mail) SendExpired(_ context.Context, d notify.OrderEmailData) error {
	return m.record("expired", d)
}
func (m *Mail) AlertPaymentClaim(_ context.Context, d notify.OrderEmailData) error {
	return m.record("alert_claim", d)
}

type provider struct{}

func (provider) SearchAreas(context.Context, string) ([]shipping.Area, error) { return nil, nil }
func (provider) GetRates(context.Context, shipping.RateInput) ([]shipping.Rate, error) {
	return []shipping.Rate{
		{Courier: "JNE", Service: "REG", Class: shipping.ClassRegular, CostIDR: 15000, ETDText: "2 - 3 days"},
		{Courier: "Gojek", Service: "Instant", Class: shipping.ClassInstant, CostIDR: 12345, ETDText: "1 - 3 Hours"},
	}, nil
}

// Env is the wired environment. Gayo has 100 g (Rp50.000) and 250 g (Rp110.000) variants.
type Env struct {
	T        testing.TB
	Ctx      context.Context
	Pool     *pgxpool.Pool
	Clk      *clock.Fake
	Settings *settings.Service
	Inv      *inventory.Service
	Disc     *discount.Service
	Orders   *orders.Service
	Checkout *checkout.Service
	Flow     *orderflow.Service
	Mail     *Mail

	Gayo, V100, V250 uuid.UUID
	seq              atomic.Int64
}

// New returns an environment without stock.
func New(t testing.TB) *Env {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(T0)
	e := &Env{T: t, Ctx: context.Background(), Pool: pool, Clk: clk, Mail: &Mail{}}
	e.Settings = settings.NewService(pool, clk)
	e.Inv = inventory.New(pool, clk, inventory.Config{RestDays: func(ctx context.Context) (int, error) {
		snap, err := e.Settings.Get(ctx)
		return snap.RestDays, err
	}})
	e.Disc = discount.NewService(pool, clk)
	e.Orders = orders.NewService(clk)
	e.Update(settings.Patch{
		BankAccounts:  &[]settings.BankAccount{{Bank: "BCA", AccountNumber: "1234567890", AccountName: "PT Kopi Sangrai"}},
		Origin:        &settings.Origin{AreaID: "ORIGIN-1", Address: "Jl. Roastery 1, Jakarta"},
		DailyOrderCap: ptr(100),
	})
	var err error
	e.Checkout, err = checkout.New(checkout.Deps{
		Pool: pool, Clock: clk, Settings: e.Settings, Inventory: e.Inv, Discount: e.Disc, Orders: e.Orders,
		Provider: provider{}, Captcha: captcha.NewFakeVerifier(), Notifier: e.Mail, PublicBaseURL: "https://shop.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	e.Flow, err = orderflow.New(orderflow.Deps{
		Pool: pool, Clock: clk, Settings: e.Settings, Inventory: e.Inv, Discount: e.Disc, Orders: e.Orders,
		Notifier: e.Mail, PublicBaseURL: "https://shop.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	e.Gayo = e.product("Gayo Honey", "FILTER")
	e.V100 = e.variant(e.Gayo, 100, 50000)
	e.V250 = e.variant(e.Gayo, 250, 110000)
	return e
}

// NewStocked is New with 2000 g of roasted Gayo (roast date 2026-12-20).
func NewStocked(t testing.TB) *Env {
	e := New(t)
	e.Roasted(e.Gayo, 2000, Date(2026, 12, 20))
	return e
}

func ptr[T any](v T) *T { return &v }

func Date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func (e *Env) Update(p settings.Patch) {
	e.T.Helper()
	if _, err := e.Settings.Update(e.Ctx, "tester", p); err != nil {
		e.T.Fatalf("update settings: %v", err)
	}
}

func (e *Env) product(name, typ string) uuid.UUID {
	e.T.Helper()
	n := e.seq.Add(1)
	var id uuid.UUID
	err := e.Pool.QueryRow(e.Ctx, `INSERT INTO products (slug, name, type, series, origin, process, roast_level, tasting_notes, is_active)
VALUES ($1, $2, $3, 'DAILY', 'Gayo', 'Honey', 'Medium', 'sweet', true) RETURNING id`, fmt.Sprintf("p-%d", n), name, typ).Scan(&id)
	if err != nil {
		e.T.Fatal(err)
	}
	return id
}

func (e *Env) variant(product uuid.UUID, weightG int, price int64) uuid.UUID {
	e.T.Helper()
	n := e.seq.Add(1)
	var id uuid.UUID
	err := e.Pool.QueryRow(e.Ctx, `INSERT INTO product_variants (product_id, sku, weight_g, price_idr) VALUES ($1, $2, $3, $4) RETURNING id`,
		product, fmt.Sprintf("sku-%d", n), weightG, price).Scan(&id)
	if err != nil {
		e.T.Fatal(err)
	}
	return id
}

// Roasted adds a ROASTED batch with the given roasted grams and returns its id.
func (e *Env) Roasted(product uuid.UUID, roastedG int, roastDate time.Time) uuid.UUID {
	e.T.Helper()
	green := roastedG + roastedG/5 + 1
	lot, err := e.Inv.CreateLot(e.Ctx, "tester", inventory.LotInput{Supplier: "Gayo Farm", WeightG: green, PricePerKgIDR: 150000, ReceivedAt: Date(2026, 12, 1)})
	if err != nil {
		e.T.Fatal(err)
	}
	b, err := e.Inv.PlanBatch(e.Ctx, "tester", inventory.BatchPlan{LotID: lot.ID, ProductID: product, GreenG: green, PlannedFor: roastDate})
	if err != nil {
		e.T.Fatal(err)
	}
	b, err = e.Inv.CompleteBatch(e.Ctx, "tester", b.ID, roastedG, roastDate)
	if err != nil {
		e.T.Fatal(err)
	}
	return b.ID
}

// Voucher creates an active 10% voucher unless mod changes it.
func (e *Env) Voucher(mod func(*discount.Fields)) discount.Voucher {
	e.T.Helper()
	fl := discount.Fields{Code: fmt.Sprintf("V%d", e.seq.Add(1)+100), Kind: pricing.DiscountPercent, Percent: ptr(10), IsActive: true}
	if mod != nil {
		mod(&fl)
	}
	v, err := e.Disc.Create(e.Ctx, "tester", fl)
	if err != nil {
		e.T.Fatal(err)
	}
	return v
}

// Input is a valid checkout request (2 x 100 g + 1 x 250 g = Rp210.000) with a fresh idempotency key.
func (e *Env) Input(mod ...func(*checkout.Input)) checkout.Input {
	in := checkout.Input{
		IdempotencyKey: fmt.Sprintf("key-%016d", e.seq.Add(1)),
		ClientIP:       "203.0.113.7",
		CaptchaToken:   captcha.DevToken,
		Items:          []checkout.Item{{VariantID: e.V100, Qty: 2}, {VariantID: e.V250, Qty: 1}},
		CustomerName:   "Budi Santoso",
		Phone:          "0812-3456-7890",
		Email:          "Budi@Example.com",
		Address:        "Jl. Kopi No. 1, RT 02/RW 03",
		PostalCode:     "12430", DestinationAreaID: "FAKE-JKT-CILANDAK",
		Courier: "JNE", Service: "REG", Class: shipping.ClassRegular,
	}
	for _, m := range mod {
		if m != nil {
			m(&in)
		}
	}
	return in
}

// Order creates an order through checkout and fails the test on any error.
func (e *Env) Order(mod ...func(*checkout.Input)) checkout.Created {
	e.T.Helper()
	res, err := e.Checkout.Create(e.Ctx, e.Input(mod...))
	if err != nil {
		e.T.Fatalf("create order: %v", err)
	}
	return res.Created
}

// Count runs a single-integer query.
func (e *Env) Count(query string, args ...any) int {
	e.T.Helper()
	var n int
	if err := e.Pool.QueryRow(e.Ctx, query, args...).Scan(&n); err != nil {
		e.T.Fatalf("%s: %v", query, err)
	}
	return n
}

// Status returns the stored status of an order.
func (e *Env) Status(id uuid.UUID) string {
	e.T.Helper()
	var s string
	if err := e.Pool.QueryRow(e.Ctx, `SELECT status FROM orders WHERE id = $1`, id).Scan(&s); err != nil {
		e.T.Fatal(err)
	}
	return s
}

// Exec runs a statement and fails the test on error.
func (e *Env) Exec(query string, args ...any) {
	e.T.Helper()
	if _, err := e.Pool.Exec(e.Ctx, query, args...); err != nil {
		e.T.Fatalf("%s: %v", query, err)
	}
}

// Counter returns the daily counter of a Jakarta date, 0 without a row.
func (e *Env) Counter(day string) int {
	e.T.Helper()
	return e.Count(`SELECT COALESCE((SELECT count FROM daily_order_counter WHERE cap_date = $1::date), 0)`, day)
}

// Ledger sums the ledger of one order by kind: available and on-hand deltas.
func (e *Env) Ledger(orderID uuid.UUID, kind string) (n, availableG, onHandG int) {
	e.T.Helper()
	err := e.Pool.QueryRow(e.Ctx, `SELECT count(*), COALESCE(SUM(available_delta_g), 0), COALESCE(SUM(on_hand_delta_g), 0)
FROM stock_ledger WHERE order_id = $1 AND kind = $2`, orderID, kind).Scan(&n, &availableG, &onHandG)
	if err != nil {
		e.T.Fatal(err)
	}
	return n, availableG, onHandG
}

// Due moves an order's deadline to one minute before the fake clock.
func (e *Env) Due(id uuid.UUID) {
	e.T.Helper()
	e.Exec(`UPDATE orders SET expires_at = $2 WHERE id = $1`, id, e.Clk.Now().Add(-time.Minute))
}

// Parallel runs n funcs at once and returns their results in index order.
func Parallel[T any](n int, fn func(i int) T) []T {
	out := make([]T, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			out[i] = fn(i)
		}()
	}
	close(start)
	wg.Wait()
	return out
}
