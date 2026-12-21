package checkout_test

import (
	"strings"
	"testing"
	"time"

	"smallroastery/internal/checkout"
	"smallroastery/internal/discount"
	"smallroastery/internal/pricing"
	"smallroastery/internal/shipping"
)

func withVoucher(code string) func(*checkout.Input) {
	return func(i *checkout.Input) { i.VoucherCode = code }
}

func TestVoucherApplied(t *testing.T) {
	t.Run("[DSC-01][DSC-05][DSC-07] percent voucher: discount, quota and usage row", func(t *testing.T) {
		f := newStockedFx(t)
		v := f.voucher(func(fl *discount.Fields) { fl.MaxTotalUses = ptr(5) })
		res := f.mustCreate(f.input(withVoucher(strings.ToLower(" " + v.Code + " "))))
		if res.DiscountIDR != 21000 || res.SubtotalIDR != 210000 || res.TransferAmountIDR != 204000+int64(res.UniqueCode) {
			t.Fatalf("discount=%d subtotal=%d transfer=%d, want 21000 210000 204000+code", res.DiscountIDR, res.SubtotalIDR, res.TransferAmountIDR)
		}
		var used int
		var email, phone string
		if err := f.pool.QueryRow(f.ctx, `SELECT v.used_count, u.email_normalized, u.phone_e164 FROM vouchers v JOIN voucher_usages u ON u.voucher_id = v.id WHERE u.order_id = $1`, res.OrderID).Scan(&used, &email, &phone); err != nil {
			t.Fatalf("usage row for the order: %v", err)
		}
		if used != 1 || email != "budi@example.com" || phone != "6281234567890" {
			t.Fatalf("used=%d email=%s phone=%s", used, email, phone)
		}
		if row := f.row(res.OrderNumber); row.Discount != 21000 {
			t.Fatalf("stored discount = %d", row.Discount)
		}
		if f.ntf.created[0].Discount != 21000 {
			t.Fatalf("email discount = %d", f.ntf.created[0].Discount)
		}
	})

	t.Run("[DSC-01][DSC-06] percent cap, fixed amount and shipping subsidy", func(t *testing.T) {
		f := newStockedFx(t)
		capped := f.voucher(func(fl *discount.Fields) { fl.Percent = ptr(50); fl.MaxDiscountIDR = ptr(int64(30000)) })
		fixed := f.voucher(func(fl *discount.Fields) {
			fl.Kind, fl.Percent, fl.AmountIDR = pricing.DiscountFixed, nil, ptr(int64(25000))
		})
		ship := f.voucher(func(fl *discount.Fields) { fl.Kind, fl.Percent = pricing.DiscountShipping, nil })
		shipCap := f.voucher(func(fl *discount.Fields) {
			fl.Kind, fl.Percent, fl.MaxDiscountIDR = pricing.DiscountShipping, nil, ptr(int64(5000))
		})
		for _, c := range []struct {
			code string
			want int64
		}{{capped.Code, 30000}, {fixed.Code, 25000}, {ship.Code, 15000}, {shipCap.Code, 5000}} {
			res := f.mustCreate(f.input(withVoucher(c.code)))
			if res.DiscountIDR != c.want || res.TransferAmountIDR != 210000-c.want+15000+int64(res.UniqueCode) {
				t.Fatalf("%s: discount=%d transfer=%d, want discount %d", c.code, res.DiscountIDR, res.TransferAmountIDR, c.want)
			}
		}
	})

	t.Run("[DSC-06] a discount never exceeds the subtotal", func(t *testing.T) {
		f := newStockedFx(t)
		f.prov.set([]shipping.Rate{{Courier: "Pricey", Service: "Express", Class: shipping.ClassRegular, CostIDR: 80000}}, nil)
		ship := f.voucher(func(fl *discount.Fields) { fl.Kind, fl.Percent = pricing.DiscountShipping, nil })
		res := f.mustCreate(f.input(withVoucher(ship.Code), func(i *checkout.Input) {
			i.Courier, i.Service = "Pricey", "Express"
			i.Items = []checkout.Item{{VariantID: f.v100, Qty: 1}}
		}))
		if res.SubtotalIDR != 50000 || res.DiscountIDR != 50000 || res.ShippingCostIDR != 80000 || res.TransferAmountIDR != 80000+int64(res.UniqueCode) {
			t.Fatalf("subtotal=%d discount=%d shipping=%d transfer=%d, want 50000 50000 80000 80000+code", res.SubtotalIDR, res.DiscountIDR, res.ShippingCostIDR, res.TransferAmountIDR)
		}
	})
}

func TestVoucherRejected(t *testing.T) {
	now := t0
	cases := []struct {
		name   string
		setup  func(f *fx) string // returns the code to send
		reason discount.Reason
	}{
		{"unknown code", func(f *fx) string { return "NOSUCH" }, discount.ReasonNotFound},
		{"inactive", func(f *fx) string { return f.voucher(func(fl *discount.Fields) { fl.IsActive = false }).Code }, discount.ReasonInactive},
		{"expired", func(f *fx) string {
			return f.voucher(func(fl *discount.Fields) { fl.EndsAt = ptr(now.Add(-time.Hour)) }).Code
		}, discount.ReasonExpired},
		{"not started", func(f *fx) string {
			return f.voucher(func(fl *discount.Fields) { fl.StartsAt = ptr(now.Add(time.Hour)) }).Code
		}, discount.ReasonNotStarted},
		{"below minimum spend", func(f *fx) string { return f.voucher(func(fl *discount.Fields) { fl.MinSpendIDR = 500000 }).Code }, discount.ReasonMinSpend},
	}
	for _, c := range cases {
		t.Run("[DSC-03] "+c.name+" gives 422 with its reason and keeps stock, slot and quota free", func(t *testing.T) {
			f := newStockedFx(t)
			code := c.setup(f)
			fail := f.reject(f.input(withVoucher(code)), checkout.ErrVoucherInvalid)
			if fail.VoucherReason != c.reason {
				t.Fatalf("reason = %q, want %q", fail.VoucherReason, c.reason)
			}
			f.nothingLeaked()
		})
	}

	t.Run("[DSC-03] a 32 character code is looked up, a 33 character one is malformed", func(t *testing.T) {
		f := newStockedFx(t)
		fail := f.reject(f.input(withVoucher(strings.Repeat("A", 32))), checkout.ErrVoucherInvalid)
		if fail.VoucherReason != discount.ReasonNotFound {
			t.Fatalf("reason = %q, want not_found", fail.VoucherReason)
		}
		f.reject(f.input(withVoucher(strings.Repeat("A", 33))), checkout.ErrValidation)
		f.nothingLeaked()
	})

	t.Run("[DSC-03] quota exhausted by an earlier order", func(t *testing.T) {
		f := newStockedFx(t)
		v := f.voucher(func(fl *discount.Fields) { fl.MaxTotalUses = ptr(1) })
		f.mustCreate(f.input(withVoucher(v.Code)))
		fail := f.reject(f.input(withVoucher(v.Code)), checkout.ErrVoucherInvalid)
		if fail.VoucherReason != discount.ReasonQuotaExhausted {
			t.Fatalf("reason = %q", fail.VoucherReason)
		}
		if f.orderCount() != 1 || f.reserveRows() != 1 || f.counter("2026-12-22") != 1 {
			t.Fatalf("orders=%d reserve rows=%d counter=%d, want 1 1 1 (the loser left nothing)", f.orderCount(), f.reserveRows(), f.counter("2026-12-22"))
		}
	})

	t.Run("[DSC-04][E-05] per-buyer limit counts gmail aliases and phone formats as one buyer", func(t *testing.T) {
		f := newStockedFx(t)
		v := f.voucher(func(fl *discount.Fields) { fl.MaxPerBuyer = ptr(1) })
		f.mustCreate(f.input(withVoucher(v.Code), func(i *checkout.Input) { i.Email, i.Phone = "a.b@gmail.com", "081234567890" }))
		byEmail := f.input(withVoucher(v.Code), func(i *checkout.Input) { i.Email, i.Phone = "ab+promo@googlemail.com", "081311112222" })
		if fail := f.reject(byEmail, checkout.ErrVoucherInvalid); fail.VoucherReason != discount.ReasonPerBuyerLimit {
			t.Fatalf("by email alias: reason = %q", fail.VoucherReason)
		}
		byPhone := f.input(withVoucher(v.Code), func(i *checkout.Input) { i.Email, i.Phone = "other@example.com", "+62 812-3456-7890" })
		if fail := f.reject(byPhone, checkout.ErrVoucherInvalid); fail.VoucherReason != discount.ReasonPerBuyerLimit {
			t.Fatalf("by phone format: reason = %q", fail.VoucherReason)
		}
		f.mustCreate(f.input(withVoucher(v.Code), func(i *checkout.Input) { i.Email, i.Phone = "stranger@example.com", "081399990000" }))
		if f.orderCount() != 2 {
			t.Fatalf("orders = %d, want 2", f.orderCount())
		}
	})
}

func TestDailyCap(t *testing.T) {
	t.Run("[CAP-01][CAP-03] the order after the cap is refused with the quota message; the next day is open", func(t *testing.T) {
		f := newStockedFx(t)
		f.update(settingsCap(3))
		for range 3 {
			f.mustCreate(f.input())
		}
		fail := f.reject(f.input(), checkout.ErrDailyCapFull)
		if !strings.Contains(fail.Message, "kuota hari ini penuh") {
			t.Fatalf("message = %q, want it to say 'kuota hari ini penuh'", fail.Message)
		}
		if f.orderCount() != 3 || f.counter("2026-12-22") != 3 || f.reserveRows() != 3 {
			t.Fatalf("orders=%d counter=%d reserve rows=%d, want 3 3 3 (the refused order left nothing)", f.orderCount(), f.counter("2026-12-22"), f.reserveRows())
		}
		if e, a := f.ntf.counts(); e != 3 || a != 3 {
			t.Fatalf("notifications = %d/%d, want 3/3", e, a)
		}
		f.clk.Advance(24 * time.Hour)
		f.mustCreate(f.input())
		if f.counter("2026-12-23") != 1 {
			t.Fatalf("counter(23) = %d, want 1", f.counter("2026-12-23"))
		}
	})

	t.Run("[CAP-03] DailyCapFull reports the state for the storefront banner", func(t *testing.T) {
		f := newStockedFx(t)
		f.update(settingsCap(2))
		full := func() bool {
			v, err := f.svc.DailyCapFull(f.ctx)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		if full() {
			t.Fatal("full with no orders")
		}
		f.mustCreate(f.input())
		if full() {
			t.Fatal("full at 1 of 2")
		}
		f.mustCreate(f.input())
		if !full() {
			t.Fatal("not full at 2 of 2")
		}
		f.clk.Advance(24 * time.Hour)
		if full() {
			t.Fatal("full on the next Jakarta day")
		}
	})

	t.Run("[CAP-02] a failed stock check gives the slot back", func(t *testing.T) {
		f := newFx(t)
		f.update(settingsCap(1))
		f.roasted(f.gayo, 100, date(2026, 12, 20))
		f.reject(f.input(), checkout.ErrOutOfStock)
		f.mustCreate(f.input(func(i *checkout.Input) { i.Items = []checkout.Item{{VariantID: f.v100, Qty: 1}} }))
	})
}

func TestUniqueTransferCode(t *testing.T) {
	t.Run("[PAY-01][PAY-16] identical orders get different nominal and codes inside 101..999", func(t *testing.T) {
		f := newFx(t)
		f.roasted(f.gayo, 10000, date(2026, 12, 20))
		seen := map[int64]bool{}
		for range 15 {
			r := f.mustCreate(f.input())
			if r.UniqueCode < 101 || r.UniqueCode > 999 || r.TransferAmountIDR != 225000+int64(r.UniqueCode) || seen[r.TransferAmountIDR] {
				t.Fatalf("code=%d transfer=%d (seen=%v)", r.UniqueCode, r.TransferAmountIDR, seen[r.TransferAmountIDR])
			}
			seen[r.TransferAmountIDR] = true
		}
	})

	t.Run("[PAY-03] a full primary range extends, then the order is refused with nothing left behind", func(t *testing.T) {
		f := newStockedFx(t)
		f.update(settingsRange(101, 101, 1001, 1001))
		a := f.mustCreate(f.input())
		b := f.mustCreate(f.input())
		if a.UniqueCode != 101 || b.UniqueCode != 1001 || b.TransferAmountIDR != 226001 {
			t.Fatalf("codes = %d, %d (transfer %d), want 101 then extended 1001 (226001)", a.UniqueCode, b.UniqueCode, b.TransferAmountIDR)
		}
		f.reject(f.input(), checkout.ErrUniqueCodeExhausted)
		if f.orderCount() != 2 || f.counter("2026-12-22") != 2 || f.reserveRows() != 2 {
			t.Fatalf("orders=%d counter=%d reserve rows=%d, want 2 2 2", f.orderCount(), f.counter("2026-12-22"), f.reserveRows())
		}
		if e, _ := f.ntf.counts(); e != 2 {
			t.Fatalf("emails = %d, want 2", e)
		}
	})

	t.Run("[PAY-04] an expired order frees its code", func(t *testing.T) {
		f := newStockedFx(t)
		f.update(settingsRange(101, 101, 1001, 1001))
		a := f.mustCreate(f.input())
		if _, err := f.pool.Exec(f.ctx, `UPDATE orders SET status = 'EXPIRED' WHERE id = $1`, a.OrderID); err != nil {
			t.Fatal(err)
		}
		if b := f.mustCreate(f.input()); b.UniqueCode != 101 {
			t.Fatalf("code = %d, want the freed 101", b.UniqueCode)
		}
	})
}
