package checkout_test

import (
	"context"
	"errors"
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
	"smallroastery/internal/orders"
	"smallroastery/internal/pricing"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
	"smallroastery/internal/testutil"
)

// t0 is Tuesday 2026-12-22 10:00 in Jakarta.
var t0 = time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)

// stubProvider answers rate requests with fixed rates and records what it saw.
type stubProvider struct {
	pool *pgxpool.Pool

	mu       sync.Mutex
	rates    []shipping.Rate
	err      error
	calls    int
	last     shipping.RateInput
	acquired []int32 // pool connections in use at each call
	hook     func()  // runs once at the next call, before the answer (outside the mutex)
}

func (p *stubProvider) SearchAreas(context.Context, string) ([]shipping.Area, error) { return nil, nil }

func (p *stubProvider) GetRates(_ context.Context, in shipping.RateInput) ([]shipping.Rate, error) {
	p.mu.Lock()
	hook := p.hook
	p.hook = nil
	p.mu.Unlock()
	if hook != nil {
		hook()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	p.last = in
	p.acquired = append(p.acquired, p.pool.Stat().AcquiredConns())
	if p.err != nil {
		return nil, p.err
	}
	return append([]shipping.Rate(nil), p.rates...), nil
}

func (p *stubProvider) set(rates []shipping.Rate, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rates, p.err = rates, err
}

// fakeNotifier records post-commit notifications and can be told to fail.
type fakeNotifier struct {
	mu      sync.Mutex
	created []notify.OrderEmailData
	alerts  []notify.OrderEmailData
	fail    error
}

func (n *fakeNotifier) SendOrderCreated(_ context.Context, d notify.OrderEmailData) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.created = append(n.created, d)
	return n.fail
}

func (n *fakeNotifier) AlertNewOrder(_ context.Context, d notify.OrderEmailData) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.alerts = append(n.alerts, d)
	return n.fail
}

func (n *fakeNotifier) counts() (emails, alerts int) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.created), len(n.alerts)
}

type fx struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	clk  *clock.Fake
	set  *settings.Service
	inv  *inventory.Service
	disc *discount.Service
	prov *stubProvider
	ntf  *fakeNotifier
	svc  *checkout.Service
	seq  atomic.Int64

	gayo           uuid.UUID // FILTER product
	v100, v250     uuid.UUID // Gayo 100 g Rp50.000, 250 g Rp110.000
	espresso, vEsp uuid.UUID // ESPRESSO product, 200 g Rp80.000
}

func newFx(t *testing.T) *fx {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(t0)
	f := &fx{t: t, ctx: context.Background(), pool: pool, clk: clk}
	f.set = settings.NewService(pool, clk)
	f.inv = inventory.New(pool, clk, inventory.Config{RestDays: func(ctx context.Context) (int, error) {
		snap, err := f.set.Get(ctx)
		return snap.RestDays, err
	}})
	f.disc = discount.NewService(pool, clk)
	f.prov = &stubProvider{pool: pool, rates: []shipping.Rate{
		{Courier: "JNE", Service: "REG", Class: shipping.ClassRegular, CostIDR: 15000, ETDText: "2 - 3 days"},
		{Courier: "SiCepat", Service: "REG", Class: shipping.ClassRegular, CostIDR: 12000, ETDText: "2 - 3 days"},
		{Courier: "Gojek", Service: "Instant", Class: shipping.ClassInstant, CostIDR: 12345, ETDText: "1 - 3 Hours"},
	}}
	f.ntf = &fakeNotifier{}
	f.update(settings.Patch{
		BankAccounts:  &[]settings.BankAccount{{Bank: "BCA", AccountNumber: "1234567890", AccountName: "PT Kopi Sangrai"}},
		Origin:        &settings.Origin{AreaID: "ORIGIN-1", Address: "Jl. Roastery 1, Jakarta"},
		DailyOrderCap: ptr(100),
	})
	var err error
	f.svc, err = checkout.New(checkout.Deps{
		Pool: pool, Clock: clk, Settings: f.set, Inventory: f.inv, Discount: f.disc, Orders: orders.NewService(clk),
		Provider: f.prov, Captcha: captcha.NewFakeVerifier(), Notifier: f.ntf, PublicBaseURL: "https://shop.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	f.gayo = f.product("Gayo Honey", "FILTER")
	f.v100 = f.variant(f.gayo, 100, 50000)
	f.v250 = f.variant(f.gayo, 250, 110000)
	f.espresso = f.product("Aceh Espresso", "ESPRESSO")
	f.vEsp = f.variant(f.espresso, 200, 80000)
	return f
}

// newStockedFx is newFx with 2000 g of roasted Gayo (roast date 2026-12-20).
func newStockedFx(t *testing.T) *fx {
	f := newFx(t)
	f.roasted(f.gayo, 2000, date(2026, 12, 20))
	return f
}

func ptr[T any](v T) *T { return &v }

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func (f *fx) update(p settings.Patch) {
	f.t.Helper()
	if _, err := f.set.Update(f.ctx, "tester", p); err != nil {
		f.t.Fatalf("update settings: %v", err)
	}
}

func (f *fx) product(name, typ string) uuid.UUID {
	f.t.Helper()
	n := f.seq.Add(1)
	var id uuid.UUID
	err := f.pool.QueryRow(f.ctx, `INSERT INTO products (slug, name, type, series, origin, process, roast_level, tasting_notes, is_active)
VALUES ($1, $2, $3, 'DAILY', 'Gayo', 'Honey', 'Medium', 'sweet', true) RETURNING id`, fmt.Sprintf("p-%d", n), name, typ).Scan(&id)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func (f *fx) variant(product uuid.UUID, weightG int, price int64) uuid.UUID {
	f.t.Helper()
	n := f.seq.Add(1)
	var id uuid.UUID
	err := f.pool.QueryRow(f.ctx, `INSERT INTO product_variants (product_id, sku, weight_g, price_idr) VALUES ($1, $2, $3, $4) RETURNING id`,
		product, fmt.Sprintf("sku-%d", n), weightG, price).Scan(&id)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

// roasted adds a ROASTED batch of the given roasted grams for the product and returns its id.
func (f *fx) roasted(product uuid.UUID, roastedG int, roastDate time.Time) uuid.UUID {
	f.t.Helper()
	green := roastedG + roastedG/5 + 1
	lot, err := f.inv.CreateLot(f.ctx, "tester", inventory.LotInput{Supplier: "Gayo Farm", WeightG: green, PricePerKgIDR: 150000, ReceivedAt: date(2026, 12, 1)})
	if err != nil {
		f.t.Fatal(err)
	}
	b, err := f.inv.PlanBatch(f.ctx, "tester", inventory.BatchPlan{LotID: lot.ID, ProductID: product, GreenG: green, PlannedFor: roastDate})
	if err != nil {
		f.t.Fatal(err)
	}
	b, err = f.inv.CompleteBatch(f.ctx, "tester", b.ID, roastedG, roastDate)
	if err != nil {
		f.t.Fatal(err)
	}
	return b.ID
}

func (f *fx) input(mod ...func(*checkout.Input)) checkout.Input {
	in := checkout.Input{
		IdempotencyKey: fmt.Sprintf("key-%016d", f.seq.Add(1)),
		ClientIP:       "203.0.113.7",
		CaptchaToken:   captcha.DevToken,
		Items:          []checkout.Item{{VariantID: f.v100, Qty: 2}, {VariantID: f.v250, Qty: 1}},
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

// mustCreate creates an order and fails the test on any error.
func (f *fx) mustCreate(in checkout.Input) checkout.Result {
	f.t.Helper()
	res, err := f.svc.Create(f.ctx, in)
	if err != nil {
		f.t.Fatalf("create: %v", err)
	}
	return res
}

// reject creates an order that must be rejected with want and returns the failure detail.
func (f *fx) reject(in checkout.Input, want error) *checkout.Failure {
	f.t.Helper()
	_, err := f.svc.Create(f.ctx, in)
	var fail *checkout.Failure
	if !errors.As(err, &fail) || !errors.Is(err, want) {
		f.t.Fatalf("create error = %v, want a *Failure matching %v", err, want)
	}
	return fail
}

func (f *fx) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, query, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fx) orderCount() int { return f.count(`SELECT count(*) FROM orders`) }

// reserveRows counts reserve ledger rows (one per allocated batch per order).
func (f *fx) reserveRows() int {
	return f.count(`SELECT count(*) FROM stock_ledger WHERE kind = 'reserve'`)
}

// counter returns the daily counter for a Jakarta date, 0 when there is no row.
func (f *fx) counter(day string) int {
	return f.count(`SELECT COALESCE((SELECT count FROM daily_order_counter WHERE cap_date = $1::date), 0)`, day)
}

// nothingLeaked asserts a rejected order left no order, reservation, slot or voucher usage behind.
func (f *fx) nothingLeaked() {
	f.t.Helper()
	if n := f.orderCount(); n != 0 {
		f.t.Errorf("orders = %d, want 0", n)
	}
	if n := f.reserveRows(); n != 0 {
		f.t.Errorf("reserve ledger rows = %d, want 0", n)
	}
	if n := f.count(`SELECT COALESCE(SUM(count), 0) FROM daily_order_counter`); n != 0 {
		f.t.Errorf("daily counter = %d, want 0", n)
	}
	if n := f.count(`SELECT count(*) FROM voucher_usages`); n != 0 {
		f.t.Errorf("voucher usages = %d, want 0", n)
	}
	if n := f.count(`SELECT COALESCE(SUM(used_count), 0) FROM vouchers`); n != 0 {
		f.t.Errorf("voucher used_count = %d, want 0", n)
	}
	if e, a := f.ntf.counts(); e != 0 || a != 0 {
		f.t.Errorf("notifications sent = %d emails, %d alerts, want none", e, a)
	}
}

// voucher creates an active voucher.
func (f *fx) voucher(mod func(*discount.Fields)) discount.Voucher {
	f.t.Helper()
	fl := discount.Fields{Code: fmt.Sprintf("V%d", f.seq.Add(1)+100), Kind: pricing.DiscountPercent, Percent: ptr(10), IsActive: true}
	if mod != nil {
		mod(&fl)
	}
	v, err := f.disc.Create(f.ctx, "tester", fl)
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

// orderRow is the stored order as the tests look at it.
type orderRow struct {
	ID                                                   uuid.UUID
	Number, Token, Status                                string
	Name, Email, EmailNorm, Phone, Address, Area, Postal string
	Subtotal, Discount, Shipping, Transfer               int64
	Code, WeightG                                        int
	CapDate, EstShip                                     string
	ExpiresAt, CreatedAt                                 time.Time
	Class                                                string
	Snapshot                                             string
	DestLat, DestLng                                     *string
}

func (f *fx) row(number string) orderRow {
	f.t.Helper()
	var o orderRow
	err := f.pool.QueryRow(f.ctx, `SELECT id, order_number, tracking_token, status, customer_name, email, email_normalized, phone_e164,
address, destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, transfer_amount_idr, unique_code,
total_weight_g, cap_date::text, est_ship_date::text, expires_at, created_at, courier_class, shipping_snapshot::text,
dest_lat::text, dest_lng::text FROM orders WHERE order_number = $1`, number).
		Scan(&o.ID, &o.Number, &o.Token, &o.Status, &o.Name, &o.Email, &o.EmailNorm, &o.Phone, &o.Address, &o.Area, &o.Postal,
			&o.Subtotal, &o.Discount, &o.Shipping, &o.Transfer, &o.Code, &o.WeightG, &o.CapDate, &o.EstShip, &o.ExpiresAt, &o.CreatedAt,
			&o.Class, &o.Snapshot, &o.DestLat, &o.DestLng)
	if err != nil {
		f.t.Fatalf("load order %s: %v", number, err)
	}
	return o
}

// parallel runs n funcs at once and collects their results in index order.
func parallel[T any](n int, fn func(i int) T) []T {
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

type outcome struct {
	res checkout.Result
	err error
}

// race creates n orders at once from the inputs and returns every outcome.
func (f *fx) race(n int, in func(i int) checkout.Input) []outcome {
	f.t.Helper()
	ins := make([]checkout.Input, n)
	for i := range ins {
		ins[i] = in(i)
	}
	return parallel(n, func(i int) outcome {
		res, err := f.svc.Create(context.Background(), ins[i])
		return outcome{res, err}
	})
}

// tally splits outcomes into successes and a count of failures per sentinel; any other error fails the test.
func (f *fx) tally(outs []outcome) (ok []checkout.Result, failed map[error]int) {
	f.t.Helper()
	failed = map[error]int{}
	sentinels := []error{checkout.ErrDailyCapFull, checkout.ErrOutOfStock, checkout.ErrIdempotencyConflict, checkout.ErrVoucherInvalid,
		checkout.ErrUniqueCodeExhausted, checkout.ErrStoreClosed, checkout.ErrShippingUnavailable, checkout.ErrValidation, checkout.ErrCaptchaFailed}
	for _, o := range outs {
		if o.err == nil {
			ok = append(ok, o.res)
			continue
		}
		matched := false
		for _, s := range sentinels {
			if errors.Is(o.err, s) {
				failed[s]++
				matched = true
				break
			}
		}
		if !matched {
			f.t.Errorf("unexpected error: %v", o.err)
		}
	}
	return ok, failed
}

func settingsCap(n int) settings.Patch { return settings.Patch{DailyOrderCap: &n} }

func settingsRange(minCode, maxCode, extMin, extMax int) settings.Patch {
	return settings.Patch{UniqueCodeRange: &settings.UniqueCodeRange{Min: minCode, Max: maxCode, ExtendedMin: extMin, ExtendedMax: extMax}}
}
