package checkout_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
	"smallroastery/internal/shipping"
)

// seen is what the default input costs: 2 x 50.000 + 110.000, no voucher, JNE REG 15.000.
var seen = tot(210000, 0, 15000)

func tot(subtotal, discount, shipping int64) checkout.Totals {
	return checkout.Totals{SubtotalIDR: subtotal, DiscountIDR: discount, ShippingIDR: shipping}
}

func expecting(t checkout.Totals) func(*checkout.Input) {
	return func(in *checkout.Input) { in.Expected = &t }
}

func jneRates(cost int64) []shipping.Rate {
	return []shipping.Rate{{Courier: "JNE", Service: "REG", Class: shipping.ClassRegular, CostIDR: cost, ETDText: "2 - 3 days"}}
}

func (f *fx) setPrice(variant uuid.UUID, price int64) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, `UPDATE product_variants SET price_idr = $2 WHERE id = $1`, variant, price); err != nil {
		f.t.Fatal(err)
	}
}

// rejectChanged expects total_changed carrying want and nothing left behind: no order, stock, quota, voucher or notification.
func (f *fx) rejectChanged(in checkout.Input, want checkout.Totals, batch uuid.UUID, stock int) {
	f.t.Helper()
	fail := f.reject(in, checkout.ErrTotalChanged)
	if fail.Totals == nil || *fail.Totals != want {
		f.t.Fatalf("totals = %+v, want %+v", fail.Totals, want)
	}
	f.nothingLeaked()
	if got := f.available(batch); got != stock {
		f.t.Fatalf("batch available = %d, want the untouched %d", got, stock)
	}
}

func TestTotalChangedAsksForApproval(t *testing.T) {
	cases := []struct {
		name   string
		shown  checkout.Totals
		setup  func(f *fx, in *checkout.Input)
		server checkout.Totals
	}{
		{"[CHK-15] a price that fell since the buyer looked", seen, func(f *fx, _ *checkout.Input) { f.setPrice(f.v100, 45000) }, tot(200000, 0, 15000)},
		{"[CHK-15] a price that rose since the buyer looked", seen, func(f *fx, _ *checkout.Input) { f.setPrice(f.v100, 55000) }, tot(220000, 0, 15000)},
		{"[CHK-15] shipping that rose", seen, func(f *fx, _ *checkout.Input) { f.prov.set(jneRates(18000), nil) }, tot(210000, 0, 18000)},
		{"[CHK-15] shipping that fell", seen, func(f *fx, _ *checkout.Input) { f.prov.set(jneRates(12000), nil) }, tot(210000, 0, 12000)},
		{"[CHK-15] a voucher typed but never applied", seen, func(f *fx, in *checkout.Input) { in.VoucherCode = f.voucher(nil).Code }, tot(210000, 21000, 15000)},
		{"[CHK-15] a discount that differs from the one shown", tot(210000, 20000, 15000), func(f *fx, in *checkout.Input) { in.VoucherCode = f.voucher(nil).Code }, tot(210000, 21000, 15000)},
		{"[CHK-15] a discount shown that no longer applies", tot(210000, 21000, 15000), func(*fx, *checkout.Input) {}, seen},
	}
	for _, c := range cases {
		t.Run(c.name+": no order, then the same key works once the buyer approves", func(t *testing.T) {
			f := newFx(t)
			batch := f.roasted(f.gayo, 2000, date(2026, 12, 20))
			in := f.input(expecting(c.shown))
			c.setup(f, &in)
			f.rejectChanged(in, c.server, batch, 2000)

			in.Expected = &c.server
			res := f.mustCreate(in)
			if res.Replayed || res.SubtotalIDR != c.server.SubtotalIDR || res.DiscountIDR != c.server.DiscountIDR || res.ShippingCostIDR != c.server.ShippingIDR {
				t.Fatalf("approved order = %+v, want the approved totals %+v and a new order", res, c.server)
			}
			if f.orderCount() != 1 || f.counter("2026-12-22") != 1 {
				t.Fatalf("orders=%d counter=%d, want 1 and 1", f.orderCount(), f.counter("2026-12-22"))
			}
			if used := f.count(`SELECT count(*) FROM voucher_usages`); (c.server.DiscountIDR > 0) != (used == 1) {
				t.Fatalf("voucher usages = %d for a discount of %d", used, c.server.DiscountIDR)
			}
		})
	}
}

func TestTotalsThatMatchAreAccepted(t *testing.T) {
	t.Run("[CHK-15] the totals the buyer saw, with a voucher, create the order", func(t *testing.T) {
		f := newStockedFx(t)
		v := f.voucher(nil)
		res := f.mustCreate(f.input(expecting(tot(210000, 21000, 15000)), func(in *checkout.Input) { in.VoucherCode = v.Code }))
		if res.Replayed || res.SubtotalIDR != 210000 || res.DiscountIDR != 21000 || res.ShippingCostIDR != 15000 {
			t.Fatalf("order = %+v", res)
		}
	})
	t.Run("[CHK-15] the unique code is not compared: two accepted orders get different codes", func(t *testing.T) {
		f := newStockedFx(t)
		a, b := f.mustCreate(f.input(expecting(seen))), f.mustCreate(f.input(expecting(seen)))
		if a.UniqueCode == b.UniqueCode || a.TransferAmountIDR == b.TransferAmountIDR {
			t.Fatalf("codes %d and %d, want different codes that both passed", a.UniqueCode, b.UniqueCode)
		}
	})
	t.Run("[CHK-15] without expected nothing is compared", func(t *testing.T) {
		f := newStockedFx(t)
		f.setPrice(f.v100, 1000)
		if res := f.mustCreate(f.input()); res.SubtotalIDR != 2*1000+110000 {
			t.Fatalf("subtotal = %d", res.SubtotalIDR)
		}
	})
}

func TestTotalChangedAndIdempotency(t *testing.T) {
	t.Run("[CHK-15][CHK-05] an order that exists is replayed whatever totals the retry carries", func(t *testing.T) {
		f := newStockedFx(t)
		in := f.input(expecting(seen))
		first := f.mustCreate(in)
		for _, stale := range []*checkout.Totals{{SubtotalIDR: 1}, nil} {
			in.Expected = stale
			again, err := f.svc.Create(f.ctx, in)
			if err != nil || !again.Replayed || again.OrderID != first.OrderID {
				t.Fatalf("retry with %+v: %+v %v, want a replay of %s", stale, again.Created, err, first.OrderNumber)
			}
		}
		if f.orderCount() != 1 {
			t.Fatalf("orders = %d, want 1", f.orderCount())
		}
	})

	t.Run("[CHK-15][CHK-05] a rejection does not lock the key: even a changed body can use it", func(t *testing.T) {
		f := newStockedFx(t)
		in := f.input(expecting(tot(1, 0, 15000)))
		f.reject(in, checkout.ErrTotalChanged)
		in.Address = "Jl. Pindah No. 9, RT 01/RW 01"
		in.Expected = &seen
		if res := f.mustCreate(in); res.Replayed || f.orderCount() != 1 {
			t.Fatalf("order after the rejection: %+v, orders = %d", res.Created, f.orderCount())
		}
	})
}

type raceTally struct {
	created int
	failed  map[error]int
}

// outcomes sorts race results; only the listed rejections are acceptable.
func (f *fx) outcomes(outs []outcome, allowed ...error) raceTally {
	f.t.Helper()
	tl := raceTally{failed: map[error]int{}}
	for _, o := range outs {
		if o.err == nil {
			tl.created++
			continue
		}
		matched := false
		for _, a := range allowed {
			if errors.Is(o.err, a) {
				tl.failed[a]++
				matched = true
			}
		}
		if !matched {
			f.t.Errorf("unexpected error: %v", o.err)
		}
	}
	return tl
}

func TestTotalChangedUnderConcurrency(t *testing.T) {
	stale := tot(1, 0, 15000)

	for round := range 3 {
		t.Run(fmt.Sprintf("[CHK-15] eight stale buyers change nothing (round %d)", round), func(t *testing.T) {
			f := newFx(t)
			batch := f.roasted(f.gayo, 2000, date(2026, 12, 20))
			tl := f.outcomes(f.race(8, func(int) checkout.Input { return f.input(expecting(stale)) }), checkout.ErrTotalChanged)
			if tl.created != 0 || tl.failed[checkout.ErrTotalChanged] != 8 {
				t.Fatalf("created=%d failed=%v, want 0 and 8 total_changed", tl.created, tl.failed)
			}
			f.nothingLeaked()
			if f.available(batch) != 2000 {
				t.Fatalf("available = %d, want the untouched 2000", f.available(batch))
			}
		})

		t.Run(fmt.Sprintf("[CHK-15] stale buyers do not take stock or quota from the ones who agreed (round %d)", round), func(t *testing.T) {
			f := newFx(t)
			batch := f.roasted(f.gayo, 3000, date(2026, 12, 20)) // room left for every stale buyer, so each one is told total_changed
			tl := f.outcomes(f.race(8, func(i int) checkout.Input {
				if i%2 == 0 {
					return f.input(expecting(seen))
				}
				return f.input(expecting(stale))
			}), checkout.ErrTotalChanged)
			if tl.created != 4 || tl.failed[checkout.ErrTotalChanged] != 4 {
				t.Fatalf("created=%d failed=%v, want 4 and 4 total_changed", tl.created, tl.failed)
			}
			if f.orderCount() != 4 || f.reserveRows() != 4 || f.counter("2026-12-22") != 4 || f.available(batch) != 3000-4*450 {
				t.Fatalf("orders=%d reserve rows=%d counter=%d available=%d, want 4 4 4 %d", f.orderCount(), f.reserveRows(), f.counter("2026-12-22"), f.available(batch), 3000-4*450)
			}
		})

		t.Run(fmt.Sprintf("[CHK-15][CAP-05] stale buyers never keep the last daily slot (round %d)", round), func(t *testing.T) {
			f := newStockedFx(t)
			f.update(settingsCap(1))
			tl := f.outcomes(f.race(6, func(i int) checkout.Input {
				if i == 0 {
					return f.input(expecting(seen))
				}
				return f.input(expecting(stale))
			}), checkout.ErrTotalChanged, checkout.ErrDailyCapFull)
			if tl.created != 1 || f.orderCount() != 1 || f.counter("2026-12-22") != 1 || f.reserveRows() != 1 {
				t.Fatalf("created=%d failed=%v orders=%d counter=%d reserve rows=%d, want the one agreeing buyer to win the slot", tl.created, tl.failed, f.orderCount(), f.counter("2026-12-22"), f.reserveRows())
			}
		})
	}
}
