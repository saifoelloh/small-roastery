package discount

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"pgregory.net/rapid"

	"smallroastery/internal/pricing"
)

func TestAdminCRUD(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	base := func(code string) Fields {
		return Fields{Code: code, Kind: pricing.DiscountPercent, Percent: ptr(10), IsActive: true}
	}

	t.Run("[DSC-01] create normalizes the code and returns stored values", func(t *testing.T) {
		f := base("  welcome-10 ")
		f.MaxDiscountIDR, f.MinSpendIDR, f.MaxTotalUses, f.MaxPerBuyer = ptr(int64(25000)), 50000, ptr(100), ptr(1)
		f.StartsAt, f.EndsAt = ptr(t0), ptr(t0.Add(24*time.Hour))
		v, err := e.svc.Create(ctx, "owner@x.id", f)
		if err != nil {
			t.Fatal(err)
		}
		if v.Code != "WELCOME-10" || v.ID == uuid.Nil || v.UsedCount != 0 || !v.CreatedAt.Equal(t0) ||
			*v.MaxDiscountIDR != 25000 || v.MinSpendIDR != 50000 || *v.MaxTotalUses != 100 || *v.MaxPerBuyer != 1 ||
			!v.StartsAt.Equal(t0) || !v.EndsAt.Equal(t0.Add(24*time.Hour)) || *v.Percent != 10 || v.Kind != pricing.DiscountPercent {
			t.Fatalf("voucher = %+v", v)
		}
		got, err := e.svc.Get(ctx, v.ID)
		if err != nil || got.Code != v.Code {
			t.Fatalf("get: %+v %v", got, err)
		}
	})

	t.Run("[DSC-01] validation rejects bad fields", func(t *testing.T) {
		mod := func(f func(*Fields)) Fields { x := base("OKCODE"); f(&x); return x }
		bad := map[string]Fields{
			"code too short":       base("AB"),
			"code too long":        base(strings64() + "AAAAAAAAA"[:0] + "A"),
			"code 33 chars":        base(strings64()[:33]),
			"code bad chars":       base("HEMAT 10"),
			"code symbol":          base("HEMAT!"),
			"empty code":           base(""),
			"unknown kind":         mod(func(f *Fields) { f.Kind = "BOGO" }),
			"percent missing":      mod(func(f *Fields) { f.Percent = nil }),
			"percent zero":         mod(func(f *Fields) { f.Percent = ptr(0) }),
			"percent 101":          mod(func(f *Fields) { f.Percent = ptr(101) }),
			"percent with amount":  mod(func(f *Fields) { f.AmountIDR = ptr(int64(1000)) }),
			"fixed missing amount": mod(func(f *Fields) { f.Kind, f.Percent = pricing.DiscountFixed, nil }),
			"fixed zero amount":    mod(func(f *Fields) { f.Kind, f.Percent, f.AmountIDR = pricing.DiscountFixed, nil, ptr(int64(0)) }),
			"fixed amount too big": mod(func(f *Fields) { f.Kind, f.Percent, f.AmountIDR = pricing.DiscountFixed, nil, ptr(int64(100000001)) }),
			"fixed with percent":   mod(func(f *Fields) { f.Kind, f.AmountIDR = pricing.DiscountFixed, ptr(int64(1000)) }),
			"fixed with cap": mod(func(f *Fields) {
				f.Kind, f.Percent, f.AmountIDR, f.MaxDiscountIDR = pricing.DiscountFixed, nil, ptr(int64(1000)), ptr(int64(5))
			}),
			"shipping with percent": mod(func(f *Fields) { f.Kind = pricing.DiscountShipping }),
			"shipping with amount":  mod(func(f *Fields) { f.Kind, f.Percent, f.AmountIDR = pricing.DiscountShipping, nil, ptr(int64(1000)) }),
			"cap zero":              mod(func(f *Fields) { f.MaxDiscountIDR = ptr(int64(0)) }),
			"cap too big":           mod(func(f *Fields) { f.MaxDiscountIDR = ptr(int64(100000001)) }),
			"negative min spend":    mod(func(f *Fields) { f.MinSpendIDR = -1 }),
			"min spend too big":     mod(func(f *Fields) { f.MinSpendIDR = 1000000001 }),
			"ends before starts":    mod(func(f *Fields) { f.StartsAt, f.EndsAt = ptr(t0), ptr(t0.Add(-time.Hour)) }),
			"ends equals starts":    mod(func(f *Fields) { f.StartsAt, f.EndsAt = ptr(t0), ptr(t0) }),
			"max total zero":        mod(func(f *Fields) { f.MaxTotalUses = ptr(0) }),
			"max total too big":     mod(func(f *Fields) { f.MaxTotalUses = ptr(1000001) }),
			"max per buyer zero":    mod(func(f *Fields) { f.MaxPerBuyer = ptr(0) }),
			"max per buyer too big": mod(func(f *Fields) { f.MaxPerBuyer = ptr(1001) }),
		}
		for name, f := range bad {
			if _, err := e.svc.Create(ctx, "o", f); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: err = %v, want ErrInvalid", name, err)
			}
		}
		good := map[string]Fields{
			"min code":    base("ABC"),
			"max code":    base(strings64()[:32]),
			"underscore":  base("A_B-C"),
			"percent 1":   mod(func(f *Fields) { f.Code = "P1"; f.Code += "X"; f.Percent = ptr(1) }),
			"percent 100": mod(func(f *Fields) { f.Code = "P100"; f.Percent = ptr(100) }),
			"fixed": mod(func(f *Fields) {
				f.Code = "FIX1"
				f.Kind, f.Percent, f.AmountIDR = pricing.DiscountFixed, nil, ptr(int64(1000))
			}),
			"shipping full": mod(func(f *Fields) { f.Code = "SHIP1"; f.Kind, f.Percent = pricing.DiscountShipping, nil }),
			"shipping cap": mod(func(f *Fields) {
				f.Code = "SHIP2"
				f.Kind, f.Percent, f.MaxDiscountIDR = pricing.DiscountShipping, nil, ptr(int64(100000000))
			}),
			"limits": mod(func(f *Fields) {
				f.Code = "LIM1"
				f.MaxTotalUses, f.MaxPerBuyer, f.MinSpendIDR = ptr(1000000), ptr(1000), 1000000000
			}),
			"cap one": mod(func(f *Fields) { f.Code = "CAP1"; f.MaxDiscountIDR = ptr(int64(1)) }),
			"fixed amount one": mod(func(f *Fields) {
				f.Code = "FIX2"
				f.Kind, f.Percent, f.AmountIDR = pricing.DiscountFixed, nil, ptr(int64(1))
			}),
		}
		for name, f := range good {
			if _, err := e.svc.Create(ctx, "o", f); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	})

	t.Run("[DSC-01] duplicate code is a conflict regardless of case", func(t *testing.T) {
		if _, err := e.svc.Create(ctx, "o", base("DUPCODE")); err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.Create(ctx, "o", base("dupcode")); !errors.Is(err, ErrConflict) {
			t.Fatalf("err = %v, want ErrConflict", err)
		}
	})

	t.Run("[DSC-01] update replaces fields; code and kind freeze after first use", func(t *testing.T) {
		v := e.voucher(t, nil)
		f := v.Fields
		f.Percent, f.MinSpendIDR, f.IsActive = ptr(20), 70000, false
		up, err := e.svc.Update(ctx, "o", v.ID, f)
		if err != nil || *up.Percent != 20 || up.MinSpendIDR != 70000 || up.IsActive {
			t.Fatalf("update: %+v %v", up, err)
		}
		f.Code = "RENAMED"
		if up, err = e.svc.Update(ctx, "o", v.ID, f); err != nil || up.Code != "RENAMED" {
			t.Fatalf("rename unused: %+v %v", up, err)
		}
		f.IsActive = true
		if _, err = e.svc.Update(ctx, "o", v.ID, f); err != nil {
			t.Fatalf("reactivate: %v", err)
		}
		if res := e.apply(t, buyer("RENAMED", 100000), uuid.New()); !res.Valid {
			t.Fatalf("apply must consume a use, got %+v", res)
		}
		f.Code = "AGAIN"
		if _, err := e.svc.Update(ctx, "o", v.ID, f); !errors.Is(err, ErrConflict) {
			t.Fatalf("rename used: err = %v, want ErrConflict", err)
		}
		f.Code, f.Kind, f.Percent, f.AmountIDR = "RENAMED", pricing.DiscountFixed, nil, ptr(int64(5000))
		if _, err := e.svc.Update(ctx, "o", v.ID, f); !errors.Is(err, ErrConflict) {
			t.Fatalf("kind used: err = %v, want ErrConflict", err)
		}
		f.Kind, f.AmountIDR, f.Percent = pricing.DiscountPercent, nil, ptr(30)
		f.Code = " renamed "
		if up, err := e.svc.Update(ctx, "o", v.ID, f); err != nil || *up.Percent != 30 || up.UsedCount != 1 {
			t.Fatalf("same code different case on used: %+v %v", up, err)
		}
	})

	t.Run("[DSC-02] quota cannot drop below used_count", func(t *testing.T) {
		v := e.voucher(t, func(f *Fields) { f.MaxTotalUses = ptr(5) })
		e.apply(t, buyer(v.Code, 100000), uuid.New())
		in := buyer(v.Code, 100000)
		in.Email, in.Phone = "dua@example.com", "081200000002"
		e.apply(t, in, uuid.New())
		f := v.Fields
		f.MaxTotalUses = ptr(1)
		if _, err := e.svc.Update(ctx, "o", v.ID, f); !errors.Is(err, ErrConflict) {
			t.Fatalf("err = %v, want ErrConflict", err)
		}
		f.MaxTotalUses = ptr(2)
		if _, err := e.svc.Update(ctx, "o", v.ID, f); err != nil {
			t.Fatalf("quota equal to used: %v", err)
		}
	})

	t.Run("[DSC-01] update and delete of a missing voucher is not_found", func(t *testing.T) {
		if _, err := e.svc.Update(ctx, "o", uuid.New(), base("ZZZ")); !errors.Is(err, ErrNotFound) {
			t.Fatalf("update: %v", err)
		}
		if err := e.svc.Delete(ctx, "o", uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("delete: %v", err)
		}
		if _, err := e.svc.Get(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
			t.Fatalf("get: %v", err)
		}
	})

	t.Run("[DSC-01] delete only unused vouchers", func(t *testing.T) {
		unused := e.voucher(t, nil)
		if err := e.svc.Delete(ctx, "o", unused.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.Get(ctx, unused.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("still there: %v", err)
		}
		used := e.voucher(t, nil)
		e.apply(t, buyer(used.Code, 100000), uuid.New())
		if err := e.svc.Delete(ctx, "o", used.ID); !errors.Is(err, ErrConflict) {
			t.Fatalf("err = %v, want ErrConflict", err)
		}
		if _, err := e.svc.Get(ctx, used.ID); err != nil {
			t.Fatalf("used voucher vanished: %v", err)
		}
	})

	t.Run("[DSC-01] list filters and pages", func(t *testing.T) {
		l := newEnv(t)
		for i, c := range []string{"ALPHA1", "ALPHA2", "BETA1", "GAMMA1"} {
			l.voucher(t, func(f *Fields) { f.Code = c; f.IsActive = i != 1 })
			l.clk.Advance(time.Minute)
		}
		res, err := l.svc.List(ctx, ListQuery{})
		if err != nil || res.Total != 4 || len(res.Items) != 4 || res.Page != 1 || res.PageSize != 20 || res.Items[0].Code != "GAMMA1" {
			t.Fatalf("all: %+v %v", res, err)
		}
		res, _ = l.svc.List(ctx, ListQuery{Q: "alpha"})
		if res.Total != 2 {
			t.Fatalf("q: %+v", res)
		}
		res, _ = l.svc.List(ctx, ListQuery{Q: "ALPHA", IsActive: ptr(true)})
		if res.Total != 1 || res.Items[0].Code != "ALPHA1" {
			t.Fatalf("q+active: %+v", res)
		}
		res, _ = l.svc.List(ctx, ListQuery{Page: 2, PageSize: 3})
		if res.Total != 4 || len(res.Items) != 1 || res.Page != 2 || res.PageSize != 3 || res.Items[0].Code != "ALPHA1" {
			t.Fatalf("page 2: %+v", res)
		}
		for _, q := range []ListQuery{{Page: -1}, {PageSize: -1}, {PageSize: 101}, {Q: strings64() + strings64()[:37]}} {
			if _, err := l.svc.List(ctx, q); !errors.Is(err, ErrInvalid) {
				t.Fatalf("%+v: err = %v", q, err)
			}
		}
		for _, q := range []ListQuery{{PageSize: 100}, {Q: strings64() + strings64()[:36]}} {
			if _, err := l.svc.List(ctx, q); err != nil {
				t.Fatalf("limit %+v rejected: %v", q, err)
			}
		}
	})

	t.Run("[DSC-01] admin actions are audited", func(t *testing.T) {
		a := newEnv(t)
		v, err := a.svc.Create(ctx, "owner@x.id", base("AUDIT1"))
		if err != nil {
			t.Fatal(err)
		}
		f := v.Fields
		f.Percent = ptr(15)
		if _, err := a.svc.Update(ctx, "owner@x.id", v.ID, f); err != nil {
			t.Fatal(err)
		}
		if err := a.svc.Delete(ctx, "owner@x.id", v.ID); err != nil {
			t.Fatal(err)
		}
		rows, err := a.pool.Query(ctx, `SELECT actor, action, entity, entity_id, before, after FROM audit_logs ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		type row struct {
			actor, action, entity, id string
			before, after             []byte
		}
		var got []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.actor, &r.action, &r.entity, &r.id, &r.before, &r.after); err != nil {
				t.Fatal(err)
			}
			got = append(got, r)
		}
		if len(got) != 3 {
			t.Fatalf("audit rows = %d, want 3: %+v", len(got), got)
		}
		for i, action := range []string{"voucher.create", "voucher.update", "voucher.delete"} {
			if got[i].actor != "owner@x.id" || got[i].action != action || got[i].entity != "voucher" || got[i].id != v.ID.String() {
				t.Errorf("row %d = %+v", i, got[i])
			}
		}
		if got[0].before != nil || got[2].after != nil || got[1].before == nil || got[1].after == nil {
			t.Errorf("before/after shape wrong: %+v", got)
		}
		var after struct{ Percent int }
		if err := json.Unmarshal(got[1].after, &after); err != nil || after.Percent != 15 {
			t.Errorf("update after = %s", got[1].after)
		}
	})

	t.Run("[DSC-01] failed admin actions leave no audit row", func(t *testing.T) {
		a := newEnv(t)
		_, _ = a.svc.Create(ctx, "o", base("AB"))
		_, _ = a.svc.Create(ctx, "o", base("GOOD1"))
		_, _ = a.svc.Create(ctx, "o", base("GOOD1"))
		_ = a.svc.Delete(ctx, "o", uuid.New())
		var n int
		if err := a.pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("audit rows = %d, %v; want 1", n, err)
		}
	})
}

func TestSubtotal(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	var pid uuid.UUID
	if err := e.pool.QueryRow(ctx, `INSERT INTO products (slug, name, type, series, is_active) VALUES ('p1', 'P', 'FILTER', 'DAILY', false) RETURNING id`).Scan(&pid); err != nil {
		t.Fatal(err)
	}
	variant := func(w int, price int64, active bool) uuid.UUID {
		var id uuid.UUID
		if err := e.pool.QueryRow(ctx, `INSERT INTO product_variants (product_id, sku, weight_g, price_idr, is_active) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			pid, fmt.Sprintf("p1-%d", w), w, price, active).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	a, b, off := variant(100, 65000, true), variant(200, 120000, true), variant(500, 250000, false)

	t.Run("[DSC-07] subtotal is server priced from variants", func(t *testing.T) {
		got, err := e.svc.Subtotal(ctx, []CartItem{{a, 2}, {b, 1}})
		if err != nil || got != 250000 {
			t.Fatalf("got %d, %v", got, err)
		}
	})
	t.Run("[DSC-07] subtotal rejects unknown, inactive and malformed carts", func(t *testing.T) {
		for name, items := range map[string][]CartItem{
			"empty":    nil,
			"unknown":  {{uuid.New(), 1}},
			"inactive": {{off, 1}},
			"qty 0":    {{a, 0}},
			"qty 21":   {{a, 21}},
			"21 lines": make21(a),
		} {
			if _, err := e.svc.Subtotal(ctx, items); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: err = %v, want ErrInvalid", name, err)
			}
		}
	})
	t.Run("[DSC-07] subtotal accepts the cart limits", func(t *testing.T) {
		for name, c := range map[string]struct {
			items []CartItem
			want  int64
		}{
			"one line, qty 20": {[]CartItem{{a, 20}}, 1300000},
			"20 lines":         {make21(a)[:20], 1300000},
		} {
			if got, err := e.svc.Subtotal(ctx, c.items); err != nil || got != c.want {
				t.Errorf("%s: got %d, %v; want %d", name, got, err, c.want)
			}
		}
	})
}

func make21(id uuid.UUID) []CartItem {
	items := make([]CartItem, 21)
	for i := range items {
		items[i] = CartItem{id, 1}
	}
	return items
}

func TestUsageInvariantProperty(t *testing.T) {
	e := newEnv(t)
	t.Run("[DSC-05] used_count stays within 0..max and equals the usage rows", func(t *testing.T) {
		rapid.Check(t, func(rt *rapid.T) {
			ctx := context.Background()
			maxUses := rapid.IntRange(1, 4).Draw(rt, "max")
			v, err := e.svc.Create(ctx, "p", Fields{Code: fmt.Sprintf("PROP%d", codeSeq.Add(1)), Kind: pricing.DiscountPercent, Percent: ptr(10), IsActive: true, MaxTotalUses: ptr(maxUses)})
			if err != nil {
				rt.Fatal(err)
			}
			orders := make([]uuid.UUID, 6)
			for i := range orders {
				orders[i] = e.order(rt)
			}
			live := map[uuid.UUID]bool{}
			steps := rapid.IntRange(1, 25).Draw(rt, "steps")
			for range steps {
				i := rapid.IntRange(0, len(orders)-1).Draw(rt, "order")
				doApply := rapid.Bool().Draw(rt, "apply")
				tx, err := e.pool.Begin(ctx)
				if err != nil {
					rt.Fatal(err)
				}
				if doApply && !live[orders[i]] {
					in := Input{Code: v.Code, Subtotal: 100000, Email: fmt.Sprintf("u%d@example.com", i), Phone: fmt.Sprintf("08120000010%d", i)}
					res, err := e.svc.Apply(ctx, tx, in, orders[i])
					if err != nil {
						rt.Fatal(err)
					}
					if res.Valid {
						live[orders[i]] = true
					}
				} else {
					released, err := e.svc.Release(ctx, tx, orders[i])
					if err != nil {
						rt.Fatal(err)
					}
					if released != live[orders[i]] {
						rt.Fatalf("released=%v but live=%v", released, live[orders[i]])
					}
					delete(live, orders[i])
				}
				if err := tx.Commit(ctx); err != nil {
					rt.Fatal(err)
				}
				used, usages := e.used(rt, v.ID)
				if used < 0 || used > maxUses || used != usages || used != len(live) {
					rt.Fatalf("used=%d usages=%d live=%d max=%d", used, usages, len(live), maxUses)
				}
			}
		})
	})
}
