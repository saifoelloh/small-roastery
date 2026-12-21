package discount

import (
	"testing"
	"time"

	"smallroastery/internal/pricing"
)

func ptr[T any](v T) *T { return &v }

var t0 = time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)

func percentV(p int, cap *int64) Voucher {
	return Voucher{Fields: Fields{Code: "HEMAT", Kind: pricing.DiscountPercent, Percent: ptr(p), MaxDiscountIDR: cap, IsActive: true}}
}

func fixedV(amount int64) Voucher {
	return Voucher{Fields: Fields{Code: "POTONG", Kind: pricing.DiscountFixed, AmountIDR: ptr(amount), IsActive: true}}
}

func shipV(cap *int64) Voucher {
	return Voucher{Fields: Fields{Code: "ONGKIR", Kind: pricing.DiscountShipping, MaxDiscountIDR: cap, IsActive: true}}
}

func TestCheck(t *testing.T) {
	with := func(v Voucher, f func(*Voucher)) Voucher { f(&v); return v }
	cases := []struct {
		name     string
		v        Voucher
		uses     int
		subtotal int64
		ship     int64
		valid    bool
		reason   Reason
		disc     int64
		min      int64
	}{
		{name: "[DSC-03] active voucher inside period", v: percentV(10, nil), subtotal: 200000, valid: true, disc: 20000},
		{name: "[DSC-03] inactive", v: with(percentV(10, nil), func(v *Voucher) { v.IsActive = false }), subtotal: 200000, reason: ReasonInactive},
		{name: "[DSC-03] not started one second before", v: with(percentV(10, nil), func(v *Voucher) { v.StartsAt = ptr(t0.Add(time.Second)) }), subtotal: 200000, reason: ReasonNotStarted},
		{name: "[DSC-03] starts exactly now is valid", v: with(percentV(10, nil), func(v *Voucher) { v.StartsAt = ptr(t0) }), subtotal: 200000, valid: true, disc: 20000},
		{name: "[DSC-03] expired exactly at ends_at", v: with(percentV(10, nil), func(v *Voucher) { v.EndsAt = ptr(t0) }), subtotal: 200000, reason: ReasonExpired},
		{name: "[DSC-03] one nanosecond before ends_at is valid", v: with(percentV(10, nil), func(v *Voucher) { v.EndsAt = ptr(t0.Add(time.Nanosecond)) }), subtotal: 200000, valid: true, disc: 20000},
		{name: "[DSC-03] expired long ago", v: with(percentV(10, nil), func(v *Voucher) { v.EndsAt = ptr(t0.Add(-24 * time.Hour)) }), subtotal: 200000, reason: ReasonExpired},
		{name: "[DSC-03] below minimum by one rupiah", v: with(percentV(10, nil), func(v *Voucher) { v.MinSpendIDR = 100000 }), subtotal: 99999, reason: ReasonMinSpend, min: 100000},
		{name: "[DSC-03] exactly at minimum is valid", v: with(percentV(10, nil), func(v *Voucher) { v.MinSpendIDR = 100000 }), subtotal: 100000, valid: true, disc: 10000},
		{name: "[DSC-03] quota exhausted", v: with(percentV(10, nil), func(v *Voucher) { v.MaxTotalUses = ptr(5); v.UsedCount = 5 }), subtotal: 200000, reason: ReasonQuotaExhausted},
		{name: "[DSC-03] last quota slot is valid", v: with(percentV(10, nil), func(v *Voucher) { v.MaxTotalUses = ptr(5); v.UsedCount = 4 }), subtotal: 200000, valid: true, disc: 20000},
		{name: "[DSC-04] per-buyer limit reached", v: with(percentV(10, nil), func(v *Voucher) { v.MaxPerBuyer = ptr(2) }), uses: 2, subtotal: 200000, reason: ReasonPerBuyerLimit},
		{name: "[DSC-04] one use below per-buyer limit is valid", v: with(percentV(10, nil), func(v *Voucher) { v.MaxPerBuyer = ptr(2) }), uses: 1, subtotal: 200000, valid: true, disc: 20000},
		{name: "[DSC-04] no per-buyer limit ignores past uses", v: percentV(10, nil), uses: 99, subtotal: 200000, valid: true, disc: 20000},
		{name: "[DSC-03] inactive wins over expired", v: with(percentV(10, nil), func(v *Voucher) { v.IsActive = false; v.EndsAt = ptr(t0) }), subtotal: 1, reason: ReasonInactive},
		{name: "[DSC-03] not started wins over minimum", v: with(percentV(10, nil), func(v *Voucher) { v.StartsAt = ptr(t0.Add(time.Hour)); v.MinSpendIDR = 5 }), subtotal: 1, reason: ReasonNotStarted},
		{name: "[DSC-03] expired wins over minimum", v: with(percentV(10, nil), func(v *Voucher) { v.EndsAt = ptr(t0); v.MinSpendIDR = 5 }), subtotal: 1, reason: ReasonExpired},
		{name: "[DSC-03] minimum wins over quota", v: with(percentV(10, nil), func(v *Voucher) { v.MinSpendIDR = 5; v.MaxTotalUses = ptr(1); v.UsedCount = 1 }), subtotal: 1, reason: ReasonMinSpend, min: 5},
		{name: "[DSC-03] quota wins over per-buyer", v: with(percentV(10, nil), func(v *Voucher) { v.MaxTotalUses = ptr(1); v.UsedCount = 1; v.MaxPerBuyer = ptr(1) }), uses: 1, subtotal: 100, reason: ReasonQuotaExhausted},
		{name: "[DSC-06] percent rounds down", v: percentV(10, nil), subtotal: 99999, valid: true, disc: 9999},
		{name: "[DSC-06] percent rounds down at 33%", v: percentV(33, nil), subtotal: 100, valid: true, disc: 33},
		{name: "[DSC-06] percent capped by max discount", v: percentV(10, ptr(int64(5000))), subtotal: 200000, valid: true, disc: 5000},
		{name: "[DSC-06] percent below cap is not raised", v: percentV(10, ptr(int64(50000))), subtotal: 200000, valid: true, disc: 20000},
		{name: "[DSC-06] 100 percent never exceeds subtotal", v: percentV(100, nil), subtotal: 77777, valid: true, disc: 77777},
		{name: "[DSC-06] fixed larger than subtotal is clamped", v: fixedV(50000), subtotal: 30000, valid: true, disc: 30000},
		{name: "[DSC-06] fixed below subtotal is exact", v: fixedV(50000), subtotal: 200000, valid: true, disc: 50000},
		{name: "[DSC-06] fixed ignores shipping", v: fixedV(50000), subtotal: 200000, ship: 9000, valid: true, disc: 50000},
		{name: "[DSC-06] shipping voucher without cap subsidises full shipping", v: shipV(nil), subtotal: 200000, ship: 15000, valid: true, disc: 15000},
		{name: "[DSC-06] shipping voucher capped below shipping", v: shipV(ptr(int64(10000))), subtotal: 200000, ship: 15000, valid: true, disc: 10000},
		{name: "[DSC-06] shipping voucher never exceeds shipping", v: shipV(ptr(int64(10000))), subtotal: 200000, ship: 8000, valid: true, disc: 8000},
		{name: "[DSC-06] shipping voucher with zero shipping gives zero", v: shipV(nil), subtotal: 200000, ship: 0, valid: true, disc: 0},
		{name: "[DSC-06] shipping voucher ignores subtotal", v: shipV(nil), subtotal: 0, ship: 12000, valid: true, disc: 12000},
		{name: "[DSC-03] rejected result carries no discount", v: with(percentV(50, nil), func(v *Voucher) { v.IsActive = false }), subtotal: 200000, reason: ReasonInactive, disc: 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := check(c.v, c.uses, Input{Subtotal: c.subtotal, ShippingCost: c.ship, Now: t0})
			if err != nil {
				t.Fatal(err)
			}
			if got.Valid != c.valid || got.Reason != c.reason || got.DiscountIDR != c.disc || got.MinSpendIDR != c.min {
				t.Fatalf("got %+v; want valid=%v reason=%q discount=%d min=%d", got, c.valid, c.reason, c.disc, c.min)
			}
		})
	}
}

func TestCheckMatchesPricing(t *testing.T) {
	t.Run("[DSC-07] preview discount equals pricing.Discount", func(t *testing.T) {
		v := percentV(15, ptr(int64(40000)))
		for _, sub := range []int64{1, 99, 100, 12345, 300000, 999999} {
			got, err := check(v, 0, Input{Subtotal: sub, Now: t0})
			if err != nil {
				t.Fatal(err)
			}
			want, _ := pricing.Discount(pricing.DiscountParams{Kind: pricing.DiscountPercent, Percent: 15, MaxDiscountIDR: 40000}, sub, 0)
			if got.DiscountIDR != want {
				t.Fatalf("subtotal %d: %d != %d", sub, got.DiscountIDR, want)
			}
		}
	})
}
