package orderflow_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"smallroastery/internal/captcha"
	"smallroastery/internal/checkout"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/shipping"
)

// areaProv answers area searches with a fixed result and rates like the orderflowtest provider.
type areaProv struct {
	areas []shipping.Area
	err   error
}

func (p areaProv) SearchAreas(context.Context, string) ([]shipping.Area, error) {
	return p.areas, p.err
}
func (areaProv) GetRates(context.Context, shipping.RateInput) ([]shipping.Rate, error) {
	return []shipping.Rate{{Courier: "JNE", Service: "REG", Class: shipping.ClassRegular, CostIDR: 15000, ETDText: "2 - 3 days"}}, nil
}

var cilandakArea = shipping.Area{ID: "FAKE-JKT-CILANDAK", Name: "Cilandak, Jakarta Selatan, DKI Jakarta. 12430", PostalCode: "12430", City: "Jakarta Selatan", Province: "DKI Jakarta"}

// orderViaAreas places an order through a checkout service whose provider serves the given area search.
func orderViaAreas(t *testing.T, e *orderflowtest.Env, p areaProv) checkout.Created {
	t.Helper()
	svc, err := checkout.New(checkout.Deps{
		Pool: e.Pool, Clock: e.Clk, Settings: e.Settings, Inventory: e.Inv, Discount: e.Disc, Orders: e.Orders,
		Provider: p, Captcha: captcha.NewFakeVerifier(), Notifier: e.Mail, PublicBaseURL: "https://shop.test",
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := svc.Create(e.Ctx, e.Input())
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	return res.Created
}

func TestTrackAddressShowsDistrictAndCity(t *testing.T) {
	t.Run("[ORD-05] district, city and postal code, never the street or the area id", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := orderViaAreas(t, e, areaProv{areas: []shipping.Area{cilandakArea}})
		v := mustTrack(t, e, o.TrackingToken)
		if v.AddressMasked != "Cilandak, Jakarta Selatan 12430" {
			t.Fatalf("address = %q", v.AddressMasked)
		}
		raw, _ := json.Marshal(v)
		for _, secret := range []string{"Jl. Kopi", "RT 02", "FAKE-JKT-CILANDAK"} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("[ORD-05] the page leaks %q: %s", secret, raw)
			}
		}
	})
	t.Run("[ORD-05] without a label (lookup failed at checkout) the page shows only the postal code", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := orderViaAreas(t, e, areaProv{err: context.DeadlineExceeded})
		if v := mustTrack(t, e, o.TrackingToken); v.AddressMasked != "12430" {
			t.Fatalf("address = %q, want just the postal code", v.AddressMasked)
		}
	})
	t.Run("[ORD-05] a stored label is trimmed, and a blank one counts as no label", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		for stored, want := range map[string]string{"  Tebet, Jakarta Selatan  ": "Tebet, Jakarta Selatan 12430", "   ": "12430", "": "12430"} {
			e.Exec(`UPDATE orders SET area_label = $2 WHERE id = $1`, o.OrderID, stored)
			if got := mustTrack(t, e, o.TrackingToken).AddressMasked; got != want {
				t.Errorf("stored %q: address = %q, want %q", stored, got, want)
			}
		}
	})
}

// UpdateAddress changes the street text only (ORD-12); the area, postal code and so the label must stay as they were.
func TestAdminAddressEditKeepsTheAreaLabel(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := orderViaAreas(t, e, areaProv{areas: []shipping.Area{cilandakArea}})
	type cols struct{ Address, Area, Postal, Label string }
	read := func() cols {
		t.Helper()
		var c cols
		if err := e.Pool.QueryRow(e.Ctx, `SELECT address, destination_area_id, postal_code, area_label FROM orders WHERE id = $1`, o.OrderID).
			Scan(&c.Address, &c.Area, &c.Postal, &c.Label); err != nil {
			t.Fatal(err)
		}
		return c
	}
	before := read()
	if before.Label != "Cilandak, Jakarta Selatan" {
		t.Fatalf("setup: label = %q", before.Label)
	}
	if _, err := e.Flow.UpdateAddress(e.Ctx, adminEmail, o.OrderID, "Jl. Baru No. 99, RT 01/RW 02"); err != nil {
		t.Fatal(err)
	}
	after := read()
	if after.Address == before.Address || after.Address != "Jl. Baru No. 99, RT 01/RW 02" {
		t.Fatalf("[ORD-12] the street was not changed: %q", after.Address)
	}
	if after.Area != before.Area || after.Postal != before.Postal || after.Label != before.Label {
		t.Fatalf("[ORD-12] the edit touched the area: before %+v after %+v", before, after)
	}
	v := mustTrack(t, e, o.TrackingToken)
	if v.AddressMasked != "Cilandak, Jakarta Selatan 12430" {
		t.Fatalf("[ORD-05] address after the edit = %q", v.AddressMasked)
	}
	if raw, _ := json.Marshal(v); strings.Contains(string(raw), "Jl. Baru") {
		t.Fatalf("[ORD-05] the new street leaks: %s", raw)
	}
}
