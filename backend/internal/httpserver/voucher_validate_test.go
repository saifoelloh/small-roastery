package httpserver_test

import (
	"fmt"
	"testing"
	"time"

	"smallroastery/internal/checkout"
	"smallroastery/internal/clock"
	"smallroastery/internal/discount"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/pricing"
)

type voucherPreview struct {
	Valid       bool    `json:"valid"`
	DiscountIDR int64   `json:"discount_idr"`
	Reason      *string `json:"reason"`
}

func validateBody(f *fenv, code string) string {
	return fmt.Sprintf(`{"code":%q,"items":[{"variant_id":%q,"qty":2},{"variant_id":%q,"qty":1}],"shipping_cost_idr":15000,"email":"budi@example.com","phone":"081234567890"}`, code, f.V100, f.V250)
}

func TestValidateVoucherHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	v := f.Voucher(nil)

	t.Run("[DSC-07] the preview equals the order created with the same cart", func(t *testing.T) {
		rec := f.do("POST", "/api/vouchers/validate", validateBody(f, v.Code), nil)
		if rec.Code != 200 {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		got := decodeJSON[voucherPreview](t, rec)
		if !got.Valid || got.DiscountIDR != 21000 || got.Reason != nil {
			t.Fatalf("preview = %+v, want valid 21000", got)
		}
		o := f.order(func(in *checkout.Input) { in.VoucherCode = v.Code })
		if o.DiscountIDR != got.DiscountIDR {
			t.Errorf("order discount %d != preview %d", o.DiscountIDR, got.DiscountIDR)
		}
	})
	t.Run("[DSC-03] an unknown code is 200 valid=false with a reason", func(t *testing.T) {
		rec := f.do("POST", "/api/vouchers/validate", validateBody(f, "NOPE"), nil)
		got := decodeJSON[voucherPreview](t, rec)
		if rec.Code != 200 || got.Valid || got.DiscountIDR != 0 || got.Reason == nil || *got.Reason != "not_found" {
			t.Errorf("status %d body %s", rec.Code, rec.Body)
		}
	})
	t.Run("[DSC-07] a bad cart is a 400", func(t *testing.T) {
		expectErr(t, f.do("POST", "/api/vouchers/validate", `{"code":"X","items":[]}`, nil), 400, "validation")
		expectErr(t, f.do("POST", "/api/vouchers/validate", `{"code":"X","items":[{"variant_id":"7b0f1c1e-0000-4000-8000-000000000000","qty":1}]}`, nil), 400, "validation")
	})
	t.Run("[DSC-07] a shipping voucher uses the shipping cost from the request", func(t *testing.T) {
		sv := f.Voucher(func(fl *discount.Fields) { fl.Kind = pricing.DiscountShipping; fl.Percent = nil })
		got := decodeJSON[voucherPreview](t, f.do("POST", "/api/vouchers/validate", validateBody(f, sv.Code), nil))
		if !got.Valid || got.DiscountIDR != 15000 {
			t.Errorf("preview = %+v, want valid 15000", got)
		}
	})
	t.Run("[DSC-07] previewing leaves the voucher unused", func(t *testing.T) {
		if got := f.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 1 {
			t.Errorf("used_count = %d, want 1 (only the real order)", got)
		}
	})
}

func TestValidateVoucherRateLimitHTTP(t *testing.T) {
	clk := clock.NewFake(orderflowtest.T0)
	limits := httpserver.NewOrderLimits(clk, httpserver.OrderLimitsConfig{
		Order:   httpserver.LimitRule{Limit: 100, Window: time.Hour},
		Lookup:  httpserver.LimitRule{Limit: 100, Window: time.Hour},
		Claim:   httpserver.LimitRule{Limit: 100, Window: time.Hour},
		Voucher: httpserver.LimitRule{Limit: 2, Window: time.Hour},
	})
	f := newFlowEnv(t, limits)
	ip := func(v string) map[string]string { return map[string]string{"X-Forwarded-For": v} }
	body := validateBody(f, "NOPE")
	for range 2 {
		if rec := f.do("POST", "/api/vouchers/validate", body, ip("198.51.100.20")); rec.Code != 200 {
			t.Fatalf("status %d", rec.Code)
		}
	}
	rec := f.do("POST", "/api/vouchers/validate", body, ip("198.51.100.20"))
	expectErr(t, rec, 429, "rate_limited")
	if rec.Header().Get("Retry-After") != "3600" {
		t.Errorf("Retry-After = %q, want 3600", rec.Header().Get("Retry-After"))
	}
	if rec := f.do("POST", "/api/vouchers/validate", body, ip("198.51.100.21")); rec.Code != 200 {
		t.Errorf("another IP: status %d, want 200", rec.Code)
	}
}
