package checkout_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
	"smallroastery/internal/settings"
)

func TestIdempotency(t *testing.T) {
	t.Run("[CHK-05][E-04] same key and body returns the same order and changes nothing", func(t *testing.T) {
		f := newStockedFx(t)
		in := f.input()
		first := f.mustCreate(in)
		again := f.mustCreate(in)
		if !again.Replayed || first.Replayed {
			t.Fatalf("replayed first=%v second=%v, want false then true", first.Replayed, again.Replayed)
		}
		if again.Created.OrderID != first.OrderID || again.OrderNumber != first.OrderNumber || again.TrackingToken != first.TrackingToken ||
			again.TransferAmountIDR != first.TransferAmountIDR || again.UniqueCode != first.UniqueCode ||
			!again.ExpiresAt.Equal(first.ExpiresAt) || !again.EstShipDate.Equal(first.EstShipDate) || again.SubtotalIDR != 210000 {
			t.Fatalf("replay differs:\nfirst %+v\nagain %+v", first.Created, again.Created)
		}
		if f.orderCount() != 1 || f.reserveRows() != 1 || f.counter("2026-12-22") != 1 {
			t.Fatalf("orders=%d reserve rows=%d counter=%d, want 1 1 1", f.orderCount(), f.reserveRows(), f.counter("2026-12-22"))
		}
		if e, a := f.ntf.counts(); e != 1 || a != 1 {
			t.Fatalf("notifications = %d emails %d alerts, want 1 and 1 (a replay sends nothing)", e, a)
		}
	})

	t.Run("[CHK-05][E-04] an order made while the rate call is in flight is replayed, not duplicated", func(t *testing.T) {
		f := newFx(t)
		b := f.roasted(f.gayo, 450, date(2026, 12, 20)) // stock for exactly one order
		in := f.input()
		var winner checkout.Result
		f.prov.hook = func() { winner = f.mustCreate(in) } // the double click lands between the first lookup and the transaction
		res, err := f.svc.Create(f.ctx, in)
		if err != nil || !res.Replayed || res.OrderID != winner.OrderID {
			t.Fatalf("outer request: %+v, %v; want a replay of %v", res.Created, err, winner.OrderID)
		}
		if f.orderCount() != 1 || f.reserveRows() != 1 || f.counter("2026-12-22") != 1 || f.available(b) != 0 {
			t.Fatalf("orders=%d reserve rows=%d counter=%d available=%d, want 1 1 1 0", f.orderCount(), f.reserveRows(), f.counter("2026-12-22"), f.available(b))
		}
	})

	t.Run("[CHK-05] the captcha token is not part of the request identity", func(t *testing.T) {
		f := newStockedFx(t)
		in := f.input()
		first := f.mustCreate(in)
		in.CaptchaToken = "a-token-that-would-fail"
		again, err := f.svc.Create(f.ctx, in)
		if err != nil || !again.Replayed || again.OrderID != first.OrderID {
			t.Fatalf("replay with a spent captcha token: %+v, %v", again.Created, err)
		}
	})

	t.Run("[CHK-05] same key with a different body is a conflict", func(t *testing.T) {
		f := newStockedFx(t)
		in := f.input()
		f.mustCreate(in)
		changes := map[string]func(*checkout.Input){
			"qty":      func(i *checkout.Input) { i.Items[0].Qty = 3 },
			"item":     func(i *checkout.Input) { i.Items = i.Items[:1] },
			"name":     func(i *checkout.Input) { i.CustomerName = "Siti" },
			"phone":    func(i *checkout.Input) { i.Phone = "081299998888" },
			"email":    func(i *checkout.Input) { i.Email = "lain@example.com" },
			"address":  func(i *checkout.Input) { i.Address = "Jl. Lain No. 99, Bandung" },
			"postal":   func(i *checkout.Input) { i.PostalCode = "40132" },
			"area":     func(i *checkout.Input) { i.DestinationAreaID = "FAKE-BDG-COBLONG" },
			"courier":  func(i *checkout.Input) { i.Courier = "SiCepat" },
			"voucher":  func(i *checkout.Input) { i.VoucherCode = "PROMO10" },
			"note":     func(i *checkout.Input) { i.Note = "tolong bubuk kasar" },
			"location": func(i *checkout.Input) { i.DestLat, i.DestLng = ptr(-6.2), ptr(106.8) },
		}
		for name, mod := range changes {
			changed := in
			changed.Items = append([]checkout.Item(nil), in.Items...)
			mod(&changed)
			f.reject(changed, checkout.ErrIdempotencyConflict)
			if f.orderCount() != 1 {
				t.Fatalf("%s: orders = %d, want still 1", name, f.orderCount())
			}
		}
	})

	t.Run("[CHK-05] item order and split lines of one variant do not change the identity", func(t *testing.T) {
		f := newStockedFx(t)
		in := f.input()
		first := f.mustCreate(in)
		same := in
		same.Items = []checkout.Item{{VariantID: f.v250, Qty: 1}, {VariantID: f.v100, Qty: 1}, {VariantID: f.v100, Qty: 1}}
		again, err := f.svc.Create(f.ctx, same)
		if err != nil || !again.Replayed || again.OrderID != first.OrderID {
			t.Fatalf("reordered cart: %+v, %v", again.Created, err)
		}
	})

	t.Run("[CHK-05] a different key makes a second order", func(t *testing.T) {
		f := newStockedFx(t)
		a, b := f.mustCreate(f.input()), f.mustCreate(f.input())
		if a.OrderID == b.OrderID || f.orderCount() != 2 {
			t.Fatalf("orders = %d, want 2 distinct", f.orderCount())
		}
	})

	t.Run("[CHK-05] a replay still works after the store closes", func(t *testing.T) {
		f := newStockedFx(t)
		in := f.input()
		first := f.mustCreate(in)
		f.update(settings.Patch{StoreOpen: ptr(false)})
		again, err := f.svc.Create(f.ctx, in)
		if err != nil || !again.Replayed || again.OrderID != first.OrderID {
			t.Fatalf("replay while closed: %+v, %v", again.Created, err)
		}
	})
}

func TestValidation(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	cases := map[string]func(*checkout.Input){
		"key too short":      func(i *checkout.Input) { i.IdempotencyKey = "short" },
		"key bad characters": func(i *checkout.Input) { i.IdempotencyKey = "key with spaces 0123456789" },
		"key too long":       func(i *checkout.Input) { i.IdempotencyKey = long(129) },
		"key 15 chars":       func(i *checkout.Input) { i.IdempotencyKey = long(15) },
		"address 9 chars":    func(i *checkout.Input) { i.Address = "Jl. Kopi1" },
		"no items":           func(i *checkout.Input) { i.Items = nil },
		"21 lines":           func(i *checkout.Input) { i.Items = manyLines(21) },
		"qty 0":              func(i *checkout.Input) { i.Items[0].Qty = 0 },
		"qty 21":             func(i *checkout.Input) { i.Items[0].Qty = 21 },
		"merged qty above 20": func(i *checkout.Input) {
			i.Items = append(i.Items, checkout.Item{VariantID: i.Items[0].VariantID, Qty: 19})
		},
		"blank name":               func(i *checkout.Input) { i.CustomerName = "   " },
		"name too long":            func(i *checkout.Input) { i.CustomerName = long(101) },
		"name control char":        func(i *checkout.Input) { i.CustomerName = "Bu\x00di" },
		"phone not mobile":         func(i *checkout.Input) { i.Phone = "0211234567" },
		"phone letters":            func(i *checkout.Input) { i.Phone = "08123abc7890" },
		"email malformed":          func(i *checkout.Input) { i.Email = "budi@" },
		"email too long":           func(i *checkout.Input) { i.Email = long(250) + "@x.id" },
		"address too short":        func(i *checkout.Input) { i.Address = "Jl. 1" },
		"address too long":         func(i *checkout.Input) { i.Address = long(501) },
		"address control char":     func(i *checkout.Input) { i.Address = "Jl. Kopi\x07 No. 1" },
		"postal 4 digits":          func(i *checkout.Input) { i.PostalCode = "1243" },
		"postal letters":           func(i *checkout.Input) { i.PostalCode = "12a30" },
		"area empty":               func(i *checkout.Input) { i.DestinationAreaID = "  " },
		"area too long":            func(i *checkout.Input) { i.DestinationAreaID = long(101) },
		"courier empty":            func(i *checkout.Input) { i.Courier = "" },
		"service empty":            func(i *checkout.Input) { i.Service = "" },
		"class unknown":            func(i *checkout.Input) { i.Class = "SAMEDAY" },
		"instant without location": func(i *checkout.Input) { instant(i); i.DestLat, i.DestLng = nil, nil },
		"lat without lng":          func(i *checkout.Input) { i.DestLat = ptr(-6.2) },
		"lat out of range":         func(i *checkout.Input) { i.DestLat, i.DestLng = ptr(91.0), ptr(106.8) },
		"lng out of range":         func(i *checkout.Input) { i.DestLat, i.DestLng = ptr(-6.2), ptr(180.5) },
		"voucher blank":            func(i *checkout.Input) { i.VoucherCode = "   " },
		"voucher too long":         func(i *checkout.Input) { i.VoucherCode = long(33) },
		"note too long":            func(i *checkout.Input) { i.Note = long(501) },
	}
	f := newStockedFx(t)
	for name, mod := range cases {
		t.Run("[CHK-02][CHK-04] rejects: "+name, func(t *testing.T) {
			before := f.orderCount()
			f.reject(f.input(mod), checkout.ErrValidation)
			f.prov.mu.Lock()
			calls := f.prov.calls
			f.prov.mu.Unlock()
			if calls != 0 {
				t.Fatalf("provider was called %d times for invalid input", calls)
			}
			if f.orderCount() != before || f.reserveRows() != 0 || f.counter("2026-12-22") != 0 {
				t.Fatal("invalid input left rows behind")
			}
		})
	}

	t.Run("[CHK-02] boundary values are accepted", func(t *testing.T) {
		g := newFx(t)
		g.roasted(g.gayo, 10000, date(2026, 12, 20))
		ok := map[string]func(*checkout.Input){
			"key 16":      func(i *checkout.Input) { i.IdempotencyKey = long(16) },
			"key 128":     func(i *checkout.Input) { i.IdempotencyKey = "k" + long(127) },
			"name 100":    func(i *checkout.Input) { i.CustomerName = long(100) },
			"address 10":  func(i *checkout.Input) { i.Address = "Jl. Kopi 1" },
			"address 500": func(i *checkout.Input) { i.Address = long(500) },
			"note 500":    func(i *checkout.Input) { i.Note = long(500) },
			"qty 20":      func(i *checkout.Input) { i.Items = []checkout.Item{{VariantID: g.v100, Qty: 20}} },
		}
		for name, mod := range ok {
			if _, err := g.svc.Create(g.ctx, g.input(mod)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
	})
}

func manyLines(n int) []checkout.Item {
	out := make([]checkout.Item, n)
	for i := range out {
		out[i] = checkout.Item{VariantID: uuid.New(), Qty: 1}
	}
	return out
}

func TestVariantMustBeSellable(t *testing.T) {
	f := newStockedFx(t)
	inactiveVariant := f.variant(f.gayo, 500, 200000)
	if _, err := f.pool.Exec(f.ctx, `UPDATE product_variants SET is_active = false WHERE id = $1`, inactiveVariant); err != nil {
		t.Fatal(err)
	}
	archived := f.product("Old Release", "FILTER")
	archivedV := f.variant(archived, 100, 40000)
	if _, err := f.pool.Exec(f.ctx, `UPDATE products SET is_archived = true WHERE id = $1`, archived); err != nil {
		t.Fatal(err)
	}
	hidden := f.product("Draft", "FILTER")
	hiddenV := f.variant(hidden, 100, 40000)
	if _, err := f.pool.Exec(f.ctx, `UPDATE products SET is_active = false WHERE id = $1`, hidden); err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]uuid.UUID{"unknown variant": uuid.New(), "inactive variant": inactiveVariant, "archived product": archivedV, "inactive product": hiddenV} {
		t.Run("[CAT-05][CAT-07] "+name+" cannot be bought", func(t *testing.T) {
			f.reject(f.input(func(i *checkout.Input) { i.Items = []checkout.Item{{VariantID: v, Qty: 1}} }), checkout.ErrValidation)
			f.nothingLeaked()
		})
	}
	t.Run("[CAT-05] a sellable variant still works beside the rejected ones", func(t *testing.T) {
		f.mustCreate(f.input())
	})
}

func TestStoreOpenSwitch(t *testing.T) {
	f := newStockedFx(t)
	f.update(settings.Patch{StoreOpen: ptr(false)})
	fail := f.reject(f.input(), checkout.ErrStoreClosed)
	if fail.Message == "" {
		t.Fatal("[CHK-09] store_closed needs a message for the banner")
	}
	f.nothingLeaked()
	f.prov.mu.Lock()
	calls := f.prov.calls
	f.prov.mu.Unlock()
	if calls != 0 {
		t.Fatalf("[CHK-09] provider called %d times while closed", calls)
	}
	f.update(settings.Patch{StoreOpen: ptr(true)})
	f.mustCreate(f.input())
}

func TestCaptcha(t *testing.T) {
	f := newStockedFx(t)
	for name, token := range map[string]string{"wrong": "nope", "empty": ""} {
		t.Run("[CHK-08] "+name+" token is rejected before anything is written", func(t *testing.T) {
			f.reject(f.input(func(i *checkout.Input) { i.CaptchaToken = token }), checkout.ErrCaptchaFailed)
			f.nothingLeaked()
		})
	}
	t.Run("[CHK-08] the dev token passes", func(t *testing.T) {
		f.mustCreate(f.input())
	})
}
