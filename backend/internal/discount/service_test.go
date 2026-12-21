package discount

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/pricing"
	"smallroastery/internal/testutil"
)

type env struct {
	pool *pgxpool.Pool
	svc  *Service
	clk  *clock.Fake
}

func newEnv(t *testing.T) env {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(t0)
	return env{pool: pool, svc: NewService(pool, clk), clk: clk}
}

var codeSeq atomic.Int64

func (e env) voucher(t *testing.T, mod func(*Fields)) Voucher {
	t.Helper()
	f := Fields{Code: fmt.Sprintf("V%d", codeSeq.Add(1)+100), Kind: pricing.DiscountPercent, Percent: ptr(10), IsActive: true}
	if mod != nil {
		mod(&f)
	}
	v, err := e.svc.Create(t.Context(), "tester", f)
	if err != nil {
		t.Fatalf("create voucher: %v", err)
	}
	return v
}

func (e env) used(t interface {
	Helper()
	Fatal(...any)
}, id uuid.UUID) (used, usages int) {
	t.Helper()
	err := e.pool.QueryRow(context.Background(),
		`SELECT v.used_count, (SELECT count(*) FROM voucher_usages WHERE voucher_id = v.id) FROM vouchers v WHERE v.id = $1`, id).Scan(&used, &usages)
	if err != nil {
		t.Fatal(err)
	}
	return used, usages
}

// inTx runs fn in a transaction and commits it.
func (e env) inTx(t testing.TB, fn func(pgx.Tx)) {
	t.Helper()
	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	fn(tx)
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// order inserts a real order and returns its id (usages point at orders).
func (e env) order(t interface {
	Helper()
	Fatal(...any)
}) uuid.UUID {
	t.Helper()
	id := uuid.New()
	e.ensure(t, id)
	return id
}

// ensure makes sure the order exists before a usage references it.
func (e env) ensure(t interface {
	Helper()
	Fatal(...any)
}, id uuid.UUID) {
	t.Helper()
	if err := testutil.EnsureOrder(context.Background(), e.pool, id); err != nil {
		t.Fatal(err)
	}
}

func (e env) apply(t testing.TB, in Input, order uuid.UUID) Result {
	t.Helper()
	e.ensure(t, order)
	var res Result
	e.inTx(t, func(tx pgx.Tx) {
		var err error
		if res, err = e.svc.Apply(context.Background(), tx, in, order); err != nil {
			t.Fatalf("apply: %v", err)
		}
	})
	return res
}

func buyer(code string, subtotal int64) Input {
	return Input{Code: code, Subtotal: subtotal, Email: "budi@example.com", Phone: "081234567890"}
}

func TestValidate(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	check := func(name string, v Voucher, in Input, wantValid bool, wantReason Reason, wantDisc int64) {
		t.Run(name, func(t *testing.T) {
			in.Code = v.Code
			got, err := e.svc.Validate(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Valid != wantValid || got.Reason != wantReason || got.DiscountIDR != wantDisc {
				t.Fatalf("got %+v; want valid=%v reason=%q discount=%d", got, wantValid, wantReason, wantDisc)
			}
		})
	}

	ok := e.voucher(t, nil)
	check("[DSC-03] valid voucher", ok, Input{Subtotal: 150000, Now: t0}, true, "", 15000)
	check("[DSC-07] zero Now uses the service clock", e.voucher(t, func(f *Fields) { f.EndsAt = ptr(t0.Add(-time.Second)) }), Input{Subtotal: 150000}, false, ReasonExpired, 0)
	check("[DSC-03] inactive", e.voucher(t, func(f *Fields) { f.IsActive = false }), Input{Subtotal: 150000, Now: t0}, false, ReasonInactive, 0)
	check("[DSC-03] not started", e.voucher(t, func(f *Fields) { f.StartsAt = ptr(t0.Add(time.Minute)) }), Input{Subtotal: 150000, Now: t0}, false, ReasonNotStarted, 0)
	check("[DSC-03] expired at ends_at", e.voucher(t, func(f *Fields) { f.EndsAt = ptr(t0) }), Input{Subtotal: 150000, Now: t0}, false, ReasonExpired, 0)
	check("[DSC-03] valid just before ends_at", e.voucher(t, func(f *Fields) { f.EndsAt = ptr(t0.Add(time.Microsecond)) }), Input{Subtotal: 150000, Now: t0}, true, "", 15000)
	min := e.voucher(t, func(f *Fields) { f.MinSpendIDR = 100000 })
	check("[DSC-03] below minimum", min, Input{Subtotal: 99999, Now: t0}, false, ReasonMinSpend, 0)
	check("[DSC-03] at minimum", min, Input{Subtotal: 100000, Now: t0}, true, "", 10000)

	t.Run("[DSC-03] unknown code is not_found", func(t *testing.T) {
		got, err := e.svc.Validate(ctx, Input{Code: "NOPE", Subtotal: 1000, Now: t0})
		if err != nil || got.Valid || got.Reason != ReasonNotFound {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("[DSC-03] malformed code is not_found, not an error", func(t *testing.T) {
		for _, c := range []string{"", "  ", "a b", "%", strings64()} {
			got, err := e.svc.Validate(ctx, Input{Code: c, Subtotal: 1000, Now: t0})
			if err != nil || got.Valid || got.Reason != ReasonNotFound {
				t.Fatalf("code %q: got %+v, %v", c, got, err)
			}
		}
	})
	t.Run("[DSC-01] code lookup ignores case and surrounding spaces", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.Code = "Kopi-Baru" })
		if v.Code != "KOPI-BARU" {
			t.Fatalf("stored code = %q", v.Code)
		}
		got, err := e.svc.Validate(ctx, Input{Code: "  kopi-baru ", Subtotal: 1000, Now: t0})
		if err != nil || !got.Valid || got.VoucherID != v.ID {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("[DSC-03] quota exhausted after use", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(1) })
		e.apply(t, buyer(v.Code, 100000), uuid.New())
		got, err := e.svc.Validate(ctx, Input{Code: v.Code, Subtotal: 100000, Now: t0})
		if err != nil || got.Valid || got.Reason != ReasonQuotaExhausted {
			t.Fatalf("got %+v, %v", got, err)
		}
	})
	t.Run("[DSC-04] per-buyer limit uses email or phone, ignores unparsable identity", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxPerBuyer = ptr(1) })
		e.apply(t, buyer(v.Code, 100000), uuid.New())
		for _, in := range []Input{
			{Email: "BUDI@example.com"},
			{Phone: "+62 812-3456-7890"},
			{Email: "other@example.com", Phone: "0812 3456 7890"},
		} {
			in.Code, in.Subtotal, in.Now = v.Code, 100000, t0
			got, err := e.svc.Validate(ctx, in)
			if err != nil || got.Valid || got.Reason != ReasonPerBuyerLimit {
				t.Fatalf("%+v: got %+v, %v", in, got, err)
			}
		}
		for _, in := range []Input{{}, {Email: "nobody@example.com", Phone: "081111111111"}, {Email: "not-an-email", Phone: "123"}} {
			in.Code, in.Subtotal, in.Now = v.Code, 100000, t0
			got, err := e.svc.Validate(ctx, in)
			if err != nil || !got.Valid {
				t.Fatalf("%+v: got %+v, %v", in, got, err)
			}
		}
	})
	t.Run("[DSC-07] Validate writes nothing", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(5) })
		for range 3 {
			if _, err := e.svc.Validate(ctx, buyer(v.Code, 100000)); err != nil {
				t.Fatal(err)
			}
		}
		if used, usages := e.used(t, v.ID); used != 0 || usages != 0 {
			t.Fatalf("used=%d usages=%d", used, usages)
		}
	})
}

func strings64() string {
	b := make([]byte, 64)
	for i := range b {
		b[i] = 'A'
	}
	return string(b)
}

func TestApply(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()

	t.Run("[DSC-05] apply counts usage and stores normalized buyer", func(t *testing.T) {
		v := e.voucher(t, nil)
		order := uuid.New()
		in := Input{Code: v.Code, Subtotal: 100000, Email: " B.u.D.i+x@GMAIL.com", Phone: "0812-3456-7890", Now: t0}
		res := e.apply(t, in, order)
		if !res.Valid || res.DiscountIDR != 10000 || res.VoucherID != v.ID {
			t.Fatalf("res = %+v", res)
		}
		used, usages := e.used(t, v.ID)
		if used != 1 || usages != 1 {
			t.Fatalf("used=%d usages=%d", used, usages)
		}
		var email, phone string
		var oid uuid.UUID
		if err := e.pool.QueryRow(ctx, `SELECT email_normalized, phone_e164, order_id FROM voucher_usages WHERE voucher_id = $1`, v.ID).Scan(&email, &phone, &oid); err != nil {
			t.Fatal(err)
		}
		if email != "budi@gmail.com" || phone != "6281234567890" || oid != order {
			t.Fatalf("stored %q %q %v", email, phone, oid)
		}
	})

	t.Run("[DSC-07] preview and apply agree on the discount", func(t *testing.T) {
		cases := []Fields{
			{Kind: pricing.DiscountPercent, Percent: ptr(15), MaxDiscountIDR: ptr(int64(12345))},
			{Kind: pricing.DiscountFixed, AmountIDR: ptr(int64(70000))},
			{Kind: pricing.DiscountShipping, MaxDiscountIDR: ptr(int64(9000))},
		}
		for _, c := range cases {
			v := e.voucher(t, func(f *Fields) { c.Code = f.Code; c.IsActive = true; *f = c })
			for _, sub := range []int64{1, 50000, 123457, 900000} {
				in := Input{Code: v.Code, Subtotal: sub, ShippingCost: 25000, Now: t0}
				pv, err := e.svc.Validate(ctx, in)
				if err != nil {
					t.Fatal(err)
				}
				in.Email, in.Phone = "p@example.com", "081200000001"
				ap := e.apply(t, in, uuid.New())
				if pv.DiscountIDR != ap.DiscountIDR || !pv.Valid || !ap.Valid {
					t.Fatalf("%s subtotal %d: preview %+v apply %+v", c.Kind, sub, pv, ap)
				}
			}
		}
	})

	t.Run("[DSC-03] apply rejects with reason and writes nothing", func(t *testing.T) {
		for reason, mod := range map[Reason]func(*Fields){
			ReasonInactive:   func(f *Fields) { f.IsActive = false },
			ReasonExpired:    func(f *Fields) { f.EndsAt = ptr(t0) },
			ReasonNotStarted: func(f *Fields) { f.StartsAt = ptr(t0.Add(time.Hour)) },
			ReasonMinSpend:   func(f *Fields) { f.MinSpendIDR = 200000 },
		} {
			v := e.voucher(t, mod)
			res := e.apply(t, buyer(v.Code, 100000), uuid.New())
			if res.Valid || res.Reason != reason {
				t.Fatalf("%s: got %+v", reason, res)
			}
			if used, usages := e.used(t, v.ID); used != 0 || usages != 0 {
				t.Fatalf("%s: used=%d usages=%d", reason, used, usages)
			}
		}
		res := e.apply(t, buyer("NOSUCH", 100000), uuid.New())
		if res.Valid || res.Reason != ReasonNotFound {
			t.Fatalf("got %+v", res)
		}
	})

	t.Run("[DSC-03] quota: second apply on the last slot is rejected", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(1) })
		a := e.apply(t, buyer(v.Code, 100000), uuid.New())
		in := buyer(v.Code, 100000)
		in.Email, in.Phone = "lain@example.com", "081200000009"
		b := e.apply(t, in, uuid.New())
		if !a.Valid || b.Valid || b.Reason != ReasonQuotaExhausted {
			t.Fatalf("a=%+v b=%+v", a, b)
		}
		if used, usages := e.used(t, v.ID); used != 1 || usages != 1 {
			t.Fatalf("used=%d usages=%d", used, usages)
		}
	})

	t.Run("[DSC-05] apply is part of the caller transaction", func(t *testing.T) {
		v := e.voucher(t, nil)
		tx, err := e.pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if res, err := e.svc.Apply(ctx, tx, buyer(v.Code, 100000), uuid.New()); err != nil || !res.Valid {
			t.Fatalf("%+v %v", res, err)
		}
		if err := tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if used, usages := e.used(t, v.ID); used != 0 || usages != 0 {
			t.Fatalf("used=%d usages=%d after rollback", used, usages)
		}
	})

	t.Run("[DSC-05] applying twice for one order is a conflict and does not double count", func(t *testing.T) {
		v := e.voucher(t, nil)
		order := uuid.New()
		e.apply(t, buyer(v.Code, 100000), order)
		tx, _ := e.pool.Begin(ctx)
		defer tx.Rollback(ctx) //nolint:errcheck
		if _, err := e.svc.Apply(ctx, tx, buyer(v.Code, 100000), order); !errors.Is(err, ErrConflict) {
			t.Fatalf("err = %v, want ErrConflict", err)
		}
		_ = tx.Rollback(ctx)
		if used, usages := e.used(t, v.ID); used != 1 || usages != 1 {
			t.Fatalf("used=%d usages=%d", used, usages)
		}
	})

	t.Run("[CHK-03] apply needs a valid normalizable email and phone", func(t *testing.T) {
		v := e.voucher(t, nil)
		for _, in := range []Input{
			{Code: v.Code, Subtotal: 1000, Email: "bad", Phone: "081234567890"},
			{Code: v.Code, Subtotal: 1000, Email: "a@example.com", Phone: "123"},
			{Code: v.Code, Subtotal: 1000},
		} {
			tx, _ := e.pool.Begin(ctx)
			if _, err := e.svc.Apply(ctx, tx, in, uuid.New()); !errors.Is(err, ErrInvalid) {
				t.Fatalf("%+v: err = %v, want ErrInvalid", in, err)
			}
			_ = tx.Rollback(ctx)
		}
	})
}

func TestApplyConcurrent(t *testing.T) {
	e := newEnv(t)

	run := func(t *testing.T, v Voucher, n int, in func(i int) Input) (ok int) {
		var wg sync.WaitGroup
		var okc atomic.Int32
		start := make(chan struct{})
		ords := make([]uuid.UUID, n)
		for i := range ords {
			ords[i] = e.order(t)
		}
		for i := range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				ctx := context.Background()
				tx, err := e.pool.Begin(ctx)
				if err != nil {
					t.Error(err)
					return
				}
				res, err := e.svc.Apply(ctx, tx, in(i), ords[i])
				if err != nil {
					_ = tx.Rollback(ctx)
					t.Error(err)
					return
				}
				if err := tx.Commit(ctx); err != nil {
					t.Error(err)
					return
				}
				if res.Valid {
					okc.Add(1)
				}
			}()
		}
		close(start)
		wg.Wait()
		return int(okc.Load())
	}

	t.Run("[DSC-03] two parallel applies on the last slot: exactly one wins", func(t *testing.T) {
		for round := range 5 {
			v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(1) })
			ok := run(t, v, 2, func(i int) Input {
				return Input{Code: v.Code, Subtotal: 100000, Email: fmt.Sprintf("u%d@example.com", i), Phone: fmt.Sprintf("08120000000%d", i)}
			})
			if used, usages := e.used(t, v.ID); ok != 1 || used != 1 || usages != 1 {
				t.Fatalf("round %d: ok=%d used=%d usages=%d", round, ok, used, usages)
			}
		}
	})
	t.Run("[DSC-03] many parallel applies never exceed the quota", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(3) })
		ok := run(t, v, 12, func(i int) Input {
			return Input{Code: v.Code, Subtotal: 100000, Email: fmt.Sprintf("u%d@example.com", i), Phone: fmt.Sprintf("0812000001%02d", i)}
		})
		if used, usages := e.used(t, v.ID); ok != 3 || used != 3 || usages != 3 {
			t.Fatalf("ok=%d used=%d usages=%d", ok, used, usages)
		}
	})
	t.Run("[DSC-04] parallel applies by one buyer respect the per-buyer limit", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxPerBuyer = ptr(1) })
		ok := run(t, v, 8, func(int) Input { return buyer(v.Code, 100000) })
		if used, usages := e.used(t, v.ID); ok != 1 || used != 1 || usages != 1 {
			t.Fatalf("ok=%d used=%d usages=%d", ok, used, usages)
		}
	})
}

func TestPerBuyer(t *testing.T) {
	e := newEnv(t)

	t.Run("[DSC-04] gmail aliases and differently formatted phones are one buyer", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxPerBuyer = ptr(2) })
		apply := func(email, phone string) Result {
			return e.apply(t, Input{Code: v.Code, Subtotal: 100000, Email: email, Phone: phone, Now: t0}, uuid.New())
		}
		if r := apply("b.u.d.i@gmail.com", "081234567890"); !r.Valid {
			t.Fatalf("first: %+v", r)
		}
		// gmail alias with a new phone: matches the first use by email only
		if r := apply("budi+promo@googlemail.com", "+62 877-0000-0001"); !r.Valid {
			t.Fatalf("second: %+v", r)
		}
		// first use's email alias plus second use's phone: both earlier uses match
		if r := apply("BUDI@gmail.com", "087700000001"); r.Valid || r.Reason != ReasonPerBuyerLimit {
			t.Fatalf("cross: %+v", r)
		}
		// phone only matches the first use through another format
		if r := apply("fresh@example.com", "0812 3456 7890"); !r.Valid {
			t.Fatalf("phone only: %+v", r)
		}
		// an unrelated buyer is unaffected
		if r := apply("fresh2@example.com", "081777777777"); !r.Valid {
			t.Fatalf("unrelated: %+v", r)
		}
		if used, usages := e.used(t, v.ID); used != 4 || usages != 4 {
			t.Fatalf("used=%d usages=%d", used, usages)
		}
	})

	t.Run("[DSC-04] a different voucher keeps its own per-buyer count", func(t *testing.T) {
		a := e.voucher(t, func(f *Fields) { f.MaxPerBuyer = ptr(1) })
		b := e.voucher(t, func(f *Fields) { f.MaxPerBuyer = ptr(1) })
		if r := e.apply(t, buyer(a.Code, 100000), uuid.New()); !r.Valid {
			t.Fatal(r)
		}
		if r := e.apply(t, buyer(b.Code, 100000), uuid.New()); !r.Valid {
			t.Fatalf("other voucher rejected: %+v", r)
		}
	})
}

func TestRelease(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	release := func(order uuid.UUID) bool {
		e.ensure(t, order)
		var released bool
		e.inTx(t, func(tx pgx.Tx) {
			var err error
			if released, err = e.svc.Release(ctx, tx, order); err != nil {
				t.Fatal(err)
			}
		})
		return released
	}

	t.Run("[DSC-05] release twice restores the quota exactly once", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(5) })
		o1, o2 := uuid.New(), uuid.New()
		e.apply(t, buyer(v.Code, 100000), o1)
		in := buyer(v.Code, 100000)
		in.Email, in.Phone = "dua@example.com", "081200000002"
		e.apply(t, in, o2)
		if !release(o1) {
			t.Fatal("first release reported nothing released")
		}
		if release(o1) {
			t.Fatal("second release reported a release")
		}
		if used, usages := e.used(t, v.ID); used != 1 || usages != 1 {
			t.Fatalf("used=%d usages=%d, want 1/1", used, usages)
		}
	})
	t.Run("[DSC-05] release of an order without voucher is a no-op", func(t *testing.T) {
		if release(uuid.New()) {
			t.Fatal("released something")
		}
	})
	t.Run("[DSC-05] released slot and per-buyer allowance can be used again", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(1); f.MaxPerBuyer = ptr(1) })
		o1 := uuid.New()
		e.apply(t, buyer(v.Code, 100000), o1)
		if r := e.apply(t, buyer(v.Code, 100000), uuid.New()); r.Valid {
			t.Fatal("second apply should be rejected before release")
		}
		release(o1)
		if r := e.apply(t, buyer(v.Code, 100000), uuid.New()); !r.Valid {
			t.Fatalf("after release: %+v", r)
		}
	})
	t.Run("[DSC-05] release is part of the caller transaction", func(t *testing.T) {
		v := e.voucher(t, nil)
		o := uuid.New()
		e.apply(t, buyer(v.Code, 100000), o)
		tx, _ := e.pool.Begin(ctx)
		if _, err := e.svc.Release(ctx, tx, o); err != nil {
			t.Fatal(err)
		}
		_ = tx.Rollback(ctx)
		if used, usages := e.used(t, v.ID); used != 1 || usages != 1 {
			t.Fatalf("used=%d usages=%d", used, usages)
		}
	})
}

func TestRetake(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	retake := func(in Input, order uuid.UUID) Result {
		e.ensure(t, order)
		var res Result
		e.inTx(t, func(tx pgx.Tx) {
			var err error
			if res, err = e.svc.Retake(ctx, tx, in, order); err != nil {
				t.Fatal(err)
			}
		})
		return res
	}

	t.Run("[DSC-08] retake succeeds past quota and per-buyer limits", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(1); f.MaxPerBuyer = ptr(1) })
		expired := uuid.New()
		e.apply(t, buyer(v.Code, 100000), expired)
		e.inTx(t, func(tx pgx.Tx) { _, _ = e.svc.Release(ctx, tx, expired) })
		// someone else takes the freed slot, then the expired order is recovered
		other := buyer(v.Code, 100000)
		other.Email, other.Phone = "lain@example.com", "081200000003"
		if r := e.apply(t, other, uuid.New()); !r.Valid {
			t.Fatal(r)
		}
		res := retake(buyer(v.Code, 100000), expired)
		if !res.Valid || res.DiscountIDR != 10000 || !res.QuotaExtended {
			t.Fatalf("res = %+v", res)
		}
		used, usages := e.used(t, v.ID)
		got, _ := e.svc.Get(ctx, v.ID)
		if used != 2 || usages != 2 || got.MaxTotalUses == nil || *got.MaxTotalUses != 2 {
			t.Fatalf("used=%d usages=%d max=%v", used, usages, got.MaxTotalUses)
		}
	})
	t.Run("[DSC-08] retake does not touch the quota when there is room", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(5) })
		res := retake(buyer(v.Code, 100000), uuid.New())
		got, _ := e.svc.Get(ctx, v.ID)
		if !res.Valid || res.QuotaExtended || *got.MaxTotalUses != 5 || got.UsedCount != 1 {
			t.Fatalf("res=%+v voucher=%+v", res, got)
		}
	})
	t.Run("[DSC-08] retake ignores inactive and expired state", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.IsActive = false; f.EndsAt = ptr(t0.Add(-time.Hour)) })
		if res := retake(buyer(v.Code, 100000), uuid.New()); !res.Valid {
			t.Fatalf("res = %+v", res)
		}
	})
	t.Run("[DSC-08] retake is idempotent per order", func(t *testing.T) {
		v := e.voucher(t, nil)
		o := uuid.New()
		retake(buyer(v.Code, 100000), o)
		if res := retake(buyer(v.Code, 100000), o); !res.Valid {
			t.Fatalf("res = %+v", res)
		}
		if used, usages := e.used(t, v.ID); used != 1 || usages != 1 {
			t.Fatalf("used=%d usages=%d", used, usages)
		}
	})
	t.Run("[DSC-08] retake of a missing voucher reports not_found", func(t *testing.T) {
		res := retake(buyer("GONE", 100000), uuid.New())
		if res.Valid || res.Reason != ReasonNotFound {
			t.Fatalf("res = %+v", res)
		}
	})
	t.Run("[DSC-08] release then retake round-trips the counters", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(2) })
		o := uuid.New()
		e.apply(t, buyer(v.Code, 100000), o)
		e.inTx(t, func(tx pgx.Tx) { _, _ = e.svc.Release(ctx, tx, o) })
		retake(buyer(v.Code, 100000), o)
		if used, usages := e.used(t, v.ID); used != 1 || usages != 1 {
			t.Fatalf("used=%d usages=%d", used, usages)
		}
	})
}
