package checkout_test

import (
	"errors"
	"strings"
	"testing"

	"smallroastery/internal/checkout"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
)

func TestShippingChoice(t *testing.T) {
	f := newStockedFx(t)

	t.Run("[SHP-04] the buyer picks a listed rate and pays the provider price, not a client number", func(t *testing.T) {
		res := f.mustCreate(f.input(func(i *checkout.Input) { i.Courier, i.Service = "SiCepat", "REG" }))
		if res.ShippingCostIDR != 12000 || res.TransferAmountIDR != 210000+12000+int64(res.UniqueCode) {
			t.Fatalf("shipping=%d transfer=%d, want 12000 and 222000+code", res.ShippingCostIDR, res.TransferAmountIDR)
		}
	})

	for name, mod := range map[string]func(*checkout.Input){
		"unknown courier":   func(i *checkout.Input) { i.Courier = "DHL" },
		"unknown service":   func(i *checkout.Input) { i.Service = "YES" },
		"wrong class":       func(i *checkout.Input) { i.Class = shipping.ClassInstant; i.DestLat, i.DestLng = ptr(-6.2), ptr(106.8) },
		"case differs":      func(i *checkout.Input) { i.Courier = "jne" },
		"instant as normal": func(i *checkout.Input) { i.Courier, i.Service = "Gojek", "Instant" },
	} {
		t.Run("[SHP-04] rejects "+name, func(t *testing.T) {
			f.reject(f.input(mod), checkout.ErrShippingUnavailable)
		})
	}
	if f.orderCount() != 1 || f.counter("2026-12-22") != 1 {
		t.Fatalf("[SHP-04] rejected choices left rows: orders=%d counter=%d, want only the one good order", f.orderCount(), f.counter("2026-12-22"))
	}

	t.Run("[SHP-04] a provider that returns nothing leaves no usable rate", func(t *testing.T) {
		g := newStockedFx(t)
		g.prov.set(nil, nil)
		g.reject(g.input(), checkout.ErrShippingUnavailable)
		g.nothingLeaked()
	})
}

func TestShippingFallback(t *testing.T) {
	t.Run("[SHP-06][E-07] provider error uses the flat fallback rate under its label", func(t *testing.T) {
		f := newStockedFx(t)
		f.update(settings.Patch{FlatRateFallback: &settings.FlatRate{Enabled: true, CostIDR: 20000, Label: "Tarif Flat Nasional"}})
		f.prov.set(nil, errors.New("biteship timeout"))
		res := f.mustCreate(f.input(func(i *checkout.Input) { i.Courier, i.Service = "Flat", "Tarif Flat Nasional" }))
		if res.ShippingCostIDR != 20000 || res.TransferAmountIDR != 230000+int64(res.UniqueCode) {
			t.Fatalf("shipping=%d transfer=%d, want 20000 and 230000+code", res.ShippingCostIDR, res.TransferAmountIDR)
		}
		row := f.row(res.OrderNumber)
		if row.Shipping != 20000 || !strings.Contains(row.Snapshot, `"is_fallback": true`) {
			t.Fatalf("stored shipping=%d snapshot=%s", row.Shipping, row.Snapshot)
		}
		f.reject(f.input(func(i *checkout.Input) { i.Courier, i.Service = "Flat", "Another label" }), checkout.ErrShippingUnavailable)
	})

	t.Run("[SHP-06] provider error without a flat fallback means manual confirmation, not an order", func(t *testing.T) {
		f := newStockedFx(t)
		f.prov.set(nil, errors.New("biteship down"))
		f.reject(f.input(), checkout.ErrShippingUnavailable)
		f.nothingLeaked()
	})

	t.Run("[SHP-06] a disabled flat fallback is not used", func(t *testing.T) {
		f := newStockedFx(t)
		f.update(settings.Patch{FlatRateFallback: &settings.FlatRate{Enabled: false, CostIDR: 20000, Label: "Tarif flat"}})
		f.prov.set(nil, errors.New("biteship down"))
		f.reject(f.input(func(i *checkout.Input) { i.Courier, i.Service = "Flat", "Tarif flat" }), checkout.ErrShippingUnavailable)
	})
}

func TestInstantShipping(t *testing.T) {
	f := newStockedFx(t)
	res := f.mustCreate(f.input(instant))
	row := f.row(res.OrderNumber)

	t.Run("[SHP-14] instant rate is rounded up to the instant_rounding step", func(t *testing.T) {
		if res.ShippingCostIDR != 13000 || row.Shipping != 13000 {
			t.Fatalf("shipping = %d / %d, want 12345 rounded up to 13000", res.ShippingCostIDR, row.Shipping)
		}
	})
	t.Run("[SHP-10] the pin coordinates are stored and sent to the provider", func(t *testing.T) {
		if row.Class != "INSTANT" || row.DestLat == nil || *row.DestLat != "-6.200000" || row.DestLng == nil || *row.DestLng != "106.800000" {
			t.Fatalf("class=%s lat=%v lng=%v", row.Class, row.DestLat, row.DestLng)
		}
		c := f.prov.last.DestCoord
		if c == nil || c.Lat != -6.2 || c.Lng != 106.8 {
			t.Fatalf("provider coord = %+v", c)
		}
	})
	t.Run("[SHP-14] a rounding step of 5000 changes the stored cost", func(t *testing.T) {
		g := newStockedFx(t)
		g.update(settings.Patch{InstantRounding: ptr(int64(5000))})
		r := g.mustCreate(g.input(instant))
		if r.ShippingCostIDR != 15000 {
			t.Fatalf("shipping = %d, want 15000", r.ShippingCostIDR)
		}
	})
	t.Run("[SHP-10] an instant rate that the provider does not offer is rejected", func(t *testing.T) {
		g := newStockedFx(t)
		g.prov.set([]shipping.Rate{{Courier: "JNE", Service: "REG", Class: shipping.ClassRegular, CostIDR: 15000}}, nil)
		g.reject(g.input(instant), checkout.ErrShippingUnavailable)
	})
}

func TestProviderIsCalledOutsideTheTransaction(t *testing.T) {
	f := newStockedFx(t)
	f.mustCreate(f.input())
	f.prov.mu.Lock()
	defer f.prov.mu.Unlock()
	if len(f.prov.acquired) != 1 {
		t.Fatalf("provider calls = %d, want 1", len(f.prov.acquired))
	}
	if f.prov.acquired[0] != 0 {
		t.Fatalf("[CHK-04] %d pool connection(s) were held while the provider ran: the rate call must not sit inside the transaction", f.prov.acquired[0])
	}
}
