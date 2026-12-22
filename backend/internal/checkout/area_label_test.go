package checkout_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"smallroastery/internal/captcha"
	"smallroastery/internal/checkout"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
)

var (
	cilandak  = shipping.Area{ID: "FAKE-JKT-CILANDAK", Name: "Cilandak, Jakarta Selatan, DKI Jakarta. 12430", PostalCode: "12430", City: "Jakarta Selatan", Province: "DKI Jakarta"}
	samePost  = shipping.Area{ID: "FAKE-JKT-CIPETE", Name: "Cipete Selatan, Jakarta Selatan, DKI Jakarta. 12430", PostalCode: "12430", City: "Jakarta Selatan", Province: "DKI Jakarta"}
	errLookup = errors.New("area search down")
)

// areaProvider scripts SearchAreas and leaves rates to the fixture's stub.
type areaProvider struct {
	*stubProvider
	amu      sync.Mutex
	answer   func(ctx context.Context, q string) ([]shipping.Area, error)
	queries  []string
	acquired []int32
}

func (p *areaProvider) SearchAreas(ctx context.Context, q string) ([]shipping.Area, error) {
	p.amu.Lock()
	p.queries = append(p.queries, q)
	p.acquired = append(p.acquired, p.pool.Stat().AcquiredConns())
	answer := p.answer
	p.amu.Unlock()
	return answer(ctx, q)
}

func (p *areaProvider) reply(a ...shipping.Area) {
	p.amu.Lock()
	defer p.amu.Unlock()
	p.answer = func(context.Context, string) ([]shipping.Area, error) { return a, nil }
}

func (p *areaProvider) seen() (queries []string, acquired []int32) {
	p.amu.Lock()
	defer p.amu.Unlock()
	return append([]string(nil), p.queries...), append([]int32(nil), p.acquired...)
}

// withAreas returns a checkout service over the fixture whose provider answers area searches with the given areas.
func (f *fx) withAreas(areas ...shipping.Area) (*checkout.Service, *areaProvider) {
	f.t.Helper()
	ap := &areaProvider{stubProvider: f.prov}
	ap.reply(areas...)
	svc, err := checkout.New(checkout.Deps{
		Pool: f.pool, Clock: f.clk, Settings: f.set, Inventory: f.inv, Discount: f.disc, Orders: orders.NewService(f.clk),
		Provider: ap, Captcha: captcha.NewFakeVerifier(), Notifier: f.ntf, PublicBaseURL: "https://shop.test",
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return svc, ap
}

// oneBag keeps each test order small so one stocked fixture serves many orders.
func (f *fx) oneBag(in *checkout.Input) { in.Items = []checkout.Item{{VariantID: f.v100, Qty: 1}} }

func (f *fx) areaLabel(number string) string {
	f.t.Helper()
	var s string
	if err := f.pool.QueryRow(f.ctx, `SELECT area_label FROM orders WHERE order_number = $1`, number).Scan(&s); err != nil {
		f.t.Fatalf("read area_label of %s: %v", number, err)
	}
	return s
}

func (f *fx) createWith(svc *checkout.Service, mod ...func(*checkout.Input)) checkout.Result {
	f.t.Helper()
	res, err := svc.Create(f.ctx, f.input(append([]func(*checkout.Input){f.oneBag}, mod...)...))
	if err != nil {
		f.t.Fatalf("create: %v", err)
	}
	return res
}

func TestAreaLabelLookup(t *testing.T) {
	t.Run("[ORD-05][SHP-02] the label is the matching area's district and city, found by searching the postal code", func(t *testing.T) {
		f := newStockedFx(t)
		svc, ap := f.withAreas(samePost, cilandak)
		res := f.createWith(svc)
		if got := f.areaLabel(res.OrderNumber); got != "Cilandak, Jakarta Selatan" {
			t.Fatalf("area_label = %q, want the area whose id matches, not the first result", got)
		}
		if qs, _ := ap.seen(); len(qs) != 1 || qs[0] != "12430" {
			t.Fatalf("area searches = %q, want exactly one, by postal code", qs)
		}
	})
	t.Run("[CHK-04] the lookup runs outside the database transaction", func(t *testing.T) {
		f := newStockedFx(t)
		svc, ap := f.withAreas(cilandak)
		f.createWith(svc)
		qs, held := ap.seen()
		if len(qs) != 1 || held[0] != 0 {
			t.Fatalf("searches %d, pool connections held during the search %v: the lookup must not sit inside the transaction", len(qs), held)
		}
	})
	t.Run("[ORD-05] no area with the order's id in the results leaves the label empty", func(t *testing.T) {
		f := newStockedFx(t)
		svc, _ := f.withAreas(samePost)
		res := f.createWith(svc)
		if got := f.areaLabel(res.OrderNumber); got != "" {
			t.Fatalf("area_label = %q, want empty", got)
		}
	})
	t.Run("[ORD-05] an empty result leaves the label empty", func(t *testing.T) {
		f := newStockedFx(t)
		svc, _ := f.withAreas()
		res := f.createWith(svc)
		if got := f.areaLabel(res.OrderNumber); got != "" {
			t.Fatalf("area_label = %q, want empty", got)
		}
	})
	t.Run("[ORD-05] a failing lookup still creates the order, with an empty label", func(t *testing.T) {
		f := newStockedFx(t)
		svc, ap := f.withAreas(cilandak)
		ap.amu.Lock()
		ap.answer = func(context.Context, string) ([]shipping.Area, error) { return nil, errLookup }
		ap.amu.Unlock()
		res := f.createWith(svc)
		if got := f.areaLabel(res.OrderNumber); got != "" {
			t.Fatalf("area_label = %q, want empty", got)
		}
		if n := f.orderCount(); n != 1 || f.reserveRows() == 0 || f.counter("2026-12-22") != 1 {
			t.Fatalf("orders=%d reserve rows=%d counter=%d: the order must be complete", n, f.reserveRows(), f.counter("2026-12-22"))
		}
		if e, a := f.ntf.counts(); e != 1 || a != 1 {
			t.Fatalf("notifications = %d/%d, want the usual one email and one alert", e, a)
		}
	})
}

func TestAreaLabelLookupIsBounded(t *testing.T) {
	const bound = 4 * time.Second // the lookup budget plus slack; far below the 5 s rate budget
	t.Run("[CHK-04] a provider that hangs until its context ends cannot hold the order back", func(t *testing.T) {
		f := newStockedFx(t)
		svc, ap := f.withAreas()
		ap.amu.Lock()
		ap.answer = func(ctx context.Context, _ string) ([]shipping.Area, error) { <-ctx.Done(); return nil, ctx.Err() }
		ap.amu.Unlock()
		start := time.Now()
		res := f.createWith(svc)
		if d := time.Since(start); d > bound {
			t.Fatalf("create took %v with a hanging area search", d)
		}
		if got := f.areaLabel(res.OrderNumber); got != "" {
			t.Fatalf("area_label = %q, want empty", got)
		}
	})
	t.Run("[CHK-04] a provider that ignores its context cannot hold the order back either", func(t *testing.T) {
		f := newStockedFx(t)
		svc, ap := f.withAreas()
		release := make(chan struct{})
		t.Cleanup(func() { close(release) })
		ap.amu.Lock()
		ap.answer = func(context.Context, string) ([]shipping.Area, error) {
			<-release
			return []shipping.Area{cilandak}, nil
		}
		ap.amu.Unlock()
		start := time.Now()
		res := f.createWith(svc)
		if d := time.Since(start); d > bound {
			t.Fatalf("create took %v with a stuck area search", d)
		}
		if got := f.areaLabel(res.OrderNumber); got != "" {
			t.Fatalf("area_label = %q: an answer that arrives after the budget must not be used", got)
		}
	})
}

func TestAreaLabelLookupHappensOnlyForNewOrders(t *testing.T) {
	t.Run("[CHK-05] a replay with the same key does not search again and keeps the stored label", func(t *testing.T) {
		f := newStockedFx(t)
		svc, ap := f.withAreas(cilandak)
		in := f.input(f.oneBag)
		first, err := svc.Create(f.ctx, in)
		if err != nil {
			t.Fatal(err)
		}
		ap.reply() // the provider would now answer differently
		again, err := svc.Create(f.ctx, in)
		if err != nil || !again.Replayed || again.OrderNumber != first.OrderNumber {
			t.Fatalf("replay = %+v, %v", again, err)
		}
		if qs, _ := ap.seen(); len(qs) != 1 {
			t.Fatalf("area searches = %d, want 1", len(qs))
		}
		if got := f.areaLabel(first.OrderNumber); got != "Cilandak, Jakarta Selatan" {
			t.Fatalf("area_label = %q after the replay", got)
		}
	})
	t.Run("[SHP-06] with the rate provider down the area is not searched, so checkout does not wait twice", func(t *testing.T) {
		f := newStockedFx(t)
		svc, ap := f.withAreas(cilandak)
		f.update(settings.Patch{FlatRateFallback: &settings.FlatRate{Enabled: true, CostIDR: 20000, Label: "Tarif flat"}})
		f.prov.set(nil, errLookup)
		res := f.createWith(svc, func(i *checkout.Input) { i.Courier, i.Service = "Flat", "Tarif flat" })
		if qs, _ := ap.seen(); len(qs) != 0 || f.areaLabel(res.OrderNumber) != "" {
			t.Fatalf("area searches = %d, label %q", len(qs), f.areaLabel(res.OrderNumber))
		}
	})
	t.Run("[CHK-09] a closed store is refused before any area search", func(t *testing.T) {
		f := newStockedFx(t)
		svc, ap := f.withAreas(cilandak)
		f.update(settings.Patch{StoreOpen: ptr(false)})
		f.reject2(svc, f.input(f.oneBag), checkout.ErrStoreClosed)
		if qs, _ := ap.seen(); len(qs) != 0 {
			t.Fatalf("area searches = %d for a refused order", len(qs))
		}
	})
	t.Run("[CHK-06] an order refused for stock after the lookup leaves no order behind", func(t *testing.T) {
		f := newFx(t) // no stock
		svc, _ := f.withAreas(cilandak)
		f.reject2(svc, f.input(f.oneBag), checkout.ErrOutOfStock)
		f.nothingLeaked()
	})
}

func TestAreaLabelFormat(t *testing.T) {
	cases := []struct {
		name string
		area shipping.Area
		want string
	}{
		{"district and city", cilandak, "Cilandak, Jakarta Selatan"},
		{"name without commas is the district", shipping.Area{ID: cilandak.ID, Name: "Cilandak", City: "Jakarta Selatan"}, "Cilandak, Jakarta Selatan"},
		{"district equal to the city is shown once", shipping.Area{ID: cilandak.ID, Name: "Bekasi, Bekasi, Jawa Barat. 17144", City: "Bekasi"}, "Bekasi"},
		{"no city shows the district", shipping.Area{ID: cilandak.ID, Name: "Cilandak, DKI Jakarta. 12430"}, "Cilandak"},
		{"no name shows the city", shipping.Area{ID: cilandak.ID, City: "Jakarta Selatan"}, "Jakarta Selatan"},
		{"nothing to show", shipping.Area{ID: cilandak.ID}, ""},
		{"surrounding spaces are trimmed", shipping.Area{ID: cilandak.ID, Name: "  Cilandak , x", City: " Jakarta Selatan "}, "Cilandak, Jakarta Selatan"},
		{"control characters are refused whole", shipping.Area{ID: cilandak.ID, Name: "Cilan\u0007dak, x", City: "Jakarta Selatan"}, ""},
		{"invalid UTF-8 is refused whole", shipping.Area{ID: cilandak.ID, Name: "Cilan\xffdak, x", City: "Jakarta Selatan"}, ""},
	}
	f := newStockedFx(t)
	svc, ap := f.withAreas()
	for _, c := range cases {
		t.Run("[ORD-05] "+c.name, func(t *testing.T) {
			ap.reply(c.area)
			res := f.createWith(svc)
			if got := f.areaLabel(res.OrderNumber); got != c.want {
				t.Fatalf("area_label = %q, want %q", got, c.want)
			}
		})
	}
	t.Run("[ORD-05] an absurdly long provider name is cut, not rejected", func(t *testing.T) {
		ap.reply(shipping.Area{ID: cilandak.ID, Name: "Cilandak, x", City: strings.Repeat("Kota", 200)})
		res := f.createWith(svc)
		got := f.areaLabel(res.OrderNumber)
		if n := utf8.RuneCountInString(got); n == 0 || n > 120 || !strings.HasPrefix(got, "Cilandak, Kota") || !utf8.ValidString(got) {
			t.Fatalf("area_label = %q (%d runes), want a non-empty valid label of at most 120 runes", got, n)
		}
	})
	t.Run("[ORD-05] a cut never splits a multi-byte character", func(t *testing.T) {
		ap.reply(shipping.Area{ID: cilandak.ID, Name: "é, x", City: strings.Repeat("é", 300)})
		res := f.createWith(svc)
		if got := f.areaLabel(res.OrderNumber); !utf8.ValidString(got) || utf8.RuneCountInString(got) > 120 || got == "" {
			t.Fatalf("area_label = %q", got)
		}
	})
}

// reject2 is reject for a service other than the fixture's own.
func (f *fx) reject2(svc *checkout.Service, in checkout.Input, want error) {
	f.t.Helper()
	_, err := svc.Create(f.ctx, in)
	var fail *checkout.Failure
	if !errors.As(err, &fail) || !errors.Is(err, want) {
		f.t.Fatalf("create error = %v, want a *Failure matching %v", err, want)
	}
}
