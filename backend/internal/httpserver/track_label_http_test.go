package httpserver_test

import (
	"testing"
)

func TestTrackAddressLabelHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	o := f.order()
	get := func() viewJSON {
		t.Helper()
		rec := f.do("GET", "/api/orders/track/"+o.TrackingToken, "", nil)
		if rec.Code != 200 {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		return decodeJSON[viewJSON](t, rec)
	}
	t.Run("[ORD-05] address_masked is the postal code alone while the order has no area label", func(t *testing.T) {
		if got := get().AddressMasked; got != "12430" {
			t.Fatalf("address_masked = %q", got)
		}
	})
	t.Run("[ORD-05] address_masked carries district/city and the postal code once the order has a label", func(t *testing.T) {
		f.Exec(`UPDATE orders SET area_label = 'Cilandak, Jakarta Selatan' WHERE id = $1`, o.OrderID)
		if got := get().AddressMasked; got != "Cilandak, Jakarta Selatan 12430" {
			t.Fatalf("address_masked = %q", got)
		}
	})
}
