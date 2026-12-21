package checkout_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
	"smallroastery/internal/discount"
	"smallroastery/internal/pricing"
)

// shippingCost is what the stub provider charges for JNE REG in these fixtures.
const previewShipping = 15000

func TestPreviewVoucherEqualsOrder(t *testing.T) {
	cases := map[string]struct {
		mod  func(*discount.Fields)
		want int64
	}{
		"percent":          {func(fl *discount.Fields) {}, 21000},
		"percent with cap": {func(fl *discount.Fields) { fl.MaxDiscountIDR = ptr(int64(5000)) }, 5000},
		"fixed below total": {func(fl *discount.Fields) {
			fl.Kind = pricing.DiscountFixed
			fl.Percent = nil
			fl.AmountIDR = ptr(int64(30000))
		}, 30000},
		"fixed above subtotal": {func(fl *discount.Fields) {
			fl.Kind = pricing.DiscountFixed
			fl.Percent = nil
			fl.AmountIDR = ptr(int64(999999))
		}, 210000},
		"shipping full": {func(fl *discount.Fields) { fl.Kind = pricing.DiscountShipping; fl.Percent = nil }, previewShipping},
	}
	for name, c := range cases {
		t.Run("[DSC-07] "+name+": preview equals the stored discount", func(t *testing.T) {
			f := newStockedFx(t)
			v := f.voucher(c.mod)
			in := f.input(withVoucher(v.Code))
			prev, err := f.svc.PreviewVoucher(f.ctx, checkout.PreviewInput{Code: v.Code, Items: in.Items, ShippingCostIDR: previewShipping, Email: in.Email, Phone: in.Phone})
			if err != nil {
				t.Fatalf("PreviewVoucher: %v", err)
			}
			if !prev.Valid || prev.DiscountIDR != c.want {
				t.Fatalf("preview = valid %v discount %d, want true %d", prev.Valid, prev.DiscountIDR, c.want)
			}
			res := f.mustCreate(in)
			if res.DiscountIDR != prev.DiscountIDR {
				t.Errorf("order discount %d != preview %d", res.DiscountIDR, prev.DiscountIDR)
			}
		})
	}
}

func TestPreviewVoucherRejections(t *testing.T) {
	f := newStockedFx(t)
	in := f.input()
	prev := func(code string, mod func(*checkout.PreviewInput)) (checkout.PreviewResult, error) {
		p := checkout.PreviewInput{Code: code, Items: in.Items, ShippingCostIDR: previewShipping, Email: in.Email, Phone: in.Phone}
		if mod != nil {
			mod(&p)
		}
		return f.svc.PreviewVoucher(f.ctx, p)
	}
	t.Run("[DSC-03] unknown code: invalid with reason, zero discount", func(t *testing.T) {
		r, err := prev("NOPE", nil)
		if err != nil || r.Valid || r.Reason != discount.ReasonNotFound || r.DiscountIDR != 0 {
			t.Errorf("result = %+v err %v", r, err)
		}
	})
	t.Run("[DSC-03] min spend not reached", func(t *testing.T) {
		v := f.voucher(func(fl *discount.Fields) { fl.MinSpendIDR = 211000 })
		r, err := prev(v.Code, nil)
		if err != nil || r.Valid || r.Reason != discount.ReasonMinSpend {
			t.Errorf("result = %+v err %v", r, err)
		}
		v2 := f.voucher(func(fl *discount.Fields) { fl.MinSpendIDR = 210000 })
		if r, err := prev(v2.Code, nil); err != nil || !r.Valid {
			t.Errorf("min spend equal to subtotal must pass: %+v err %v", r, err)
		}
	})
	t.Run("[DSC-07] previewing never consumes the voucher", func(t *testing.T) {
		v := f.voucher(func(fl *discount.Fields) { fl.MaxTotalUses = ptr(1) })
		for range 3 {
			if r, err := prev(v.Code, nil); err != nil || !r.Valid {
				t.Fatalf("preview: %+v %v", r, err)
			}
		}
		if f.count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID) != 0 || f.count(`SELECT count(*) FROM voucher_usages`) != 0 {
			t.Error("a preview changed used_count or wrote a usage row")
		}
	})
	t.Run("[DSC-07] an unavailable variant is a validation error", func(t *testing.T) {
		v := f.voucher(nil)
		for name, items := range map[string][]checkout.Item{
			"unknown variant": {{VariantID: uuid.New(), Qty: 1}},
			"no items":        nil,
			"zero quantity":   {{VariantID: in.Items[0].VariantID, Qty: 0}},
		} {
			_, err := prev(v.Code, func(p *checkout.PreviewInput) { p.Items = items })
			if !errors.Is(err, checkout.ErrValidation) {
				t.Errorf("%s: error = %v, want ErrValidation", name, err)
			}
		}
	})
}
