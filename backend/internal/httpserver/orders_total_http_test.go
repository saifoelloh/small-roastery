package httpserver_test

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"smallroastery/internal/discount"
	"smallroastery/internal/pricing"
)

type totals struct {
	SubtotalIDR int64 `json:"subtotal_idr"`
	DiscountIDR int64 `json:"discount_idr"`
	ShippingIDR int64 `json:"shipping_idr"`
}

type changedBody struct {
	Code   string  `json:"code"`
	Totals *totals `json:"totals"`
}

func expected(subtotal, discount, shipping int64) string {
	return fmt.Sprintf(`,"expected":{"subtotal_idr":%d,"discount_idr":%d,"shipping_idr":%d}`, subtotal, discount, shipping)
}

func (e *oenv) orderCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM orders`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *oenv) wantChanged(t *testing.T, rec *httptest.ResponseRecorder, want totals) {
	t.Helper()
	expectErr(t, rec, 409, "total_changed")
	got := decodeJSON[changedBody](t, rec)
	if got.Totals == nil || *got.Totals != want {
		t.Fatalf("totals = %+v, want %+v (body %s)", got.Totals, want, rec.Body)
	}
}

func TestCreateOrderTotalChangedHTTP(t *testing.T) {
	e := newOrderEnv(t, nil)
	courier, service, cost := e.rate(t, fmt.Sprintf(`{"variant_id":%q,"qty":2},{"variant_id":%q,"qty":1}`, e.v100, e.v200))
	now := totals{250000, 0, cost}

	t.Run("[CHK-15] the totals the buyer saw create the order, and so does leaving expected out", func(t *testing.T) {
		e := newOrderEnv(t, nil) // these orders use stock the rejections below need
		if rec := e.post(e.body(courier, service, expected(250000, 0, cost)), e.key()); rec.Code != 201 {
			t.Fatalf("matching: %d %s", rec.Code, rec.Body)
		}
		if rec := e.post(e.body(courier, service, ""), e.key()); rec.Code != 201 {
			t.Fatalf("omitted: %d %s", rec.Code, rec.Body)
		}
	})

	for name, shown := range map[string]string{
		"subtotal too high": expected(250001, 0, cost),
		"subtotal too low":  expected(249999, 0, cost),
		"discount shown":    expected(250000, 1000, cost),
		"shipping too high": expected(250000, 0, cost+1),
		"shipping too low":  expected(250000, 0, cost-1),
		"empty object":      `,"expected":{}`,
	} {
		t.Run("[CHK-15] 409 total_changed with the new totals: "+name, func(t *testing.T) {
			before := e.orderCount(t)
			e.wantChanged(t, e.post(e.body(courier, service, shown), e.key()), now)
			if n := e.orderCount(t); n != before {
				t.Fatalf("orders %d -> %d, want no new order", before, n)
			}
		})
	}

	t.Run("[CHK-15][CHK-05] a rejection leaves the key free; an existing order replays whatever expected says", func(t *testing.T) {
		e := newOrderEnv(t, nil) // the first environment has not enough stock left for a third order
		courier, service, cost := e.rate(t, fmt.Sprintf(`{"variant_id":%q,"qty":2},{"variant_id":%q,"qty":1}`, e.v100, e.v200))
		hdr := e.key()
		e.wantChanged(t, e.post(e.body(courier, service, expected(1, 0, cost)), hdr), now)
		created := e.post(e.body(courier, service, expected(250000, 0, cost)), hdr)
		if created.Code != 201 {
			t.Fatalf("same key after approval: %d %s", created.Code, created.Body)
		}
		replay := e.post(e.body(courier, service, expected(1, 0, cost)), hdr)
		if replay.Code != 200 || decodeJSON[orderBody](t, replay).OrderNumber != decodeJSON[orderBody](t, created).OrderNumber {
			t.Fatalf("replay with a stale expected: %d %s", replay.Code, replay.Body)
		}
	})

	t.Run("[CHK-15] a voucher the buyer typed but never applied shows up as a new discount", func(t *testing.T) {
		v, err := e.disc.Create(t.Context(), "t", discount.Fields{Code: "HEMAT10", Kind: pricing.DiscountPercent, Percent: ptr(10), IsActive: true})
		if err != nil {
			t.Fatal(err)
		}
		e.wantChanged(t, e.post(e.body(courier, service, fmt.Sprintf(`,"voucher_code":%q`, v.Code)+expected(250000, 0, cost)), e.key()), totals{250000, 25000, cost})
	})
}
