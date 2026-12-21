package httpserver_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/catalog"
	"smallroastery/internal/shipping"
)

const (
	originArea  = "FAKE-JKT-CILANDAK"
	destBandung = "FAKE-BDG-COBLONG"
	destTebet   = "FAKE-JKT-TEBET"
)

type rateRes struct {
	Rates []struct {
		Courier     string `json:"courier"`
		Class       string `json:"class"`
		CostIDR     int64  `json:"cost_idr"`
		EstShipDate string `json:"est_ship_date"`
		IsFallback  bool   `json:"is_fallback"`
	} `json:"rates"`
	NeedManual  bool `json:"need_manual_confirmation"`
	TotalWeight int  `json:"total_weight_g"`
}

type stock struct {
	v100, v200 uuid.UUID
}

// seedShop configures the origin and tare and creates a product with 100 g and 200 g variants.
func seedShop(t *testing.T, e senv, tare int) stock {
	t.Helper()
	body := fmt.Sprintf(`{"origin":{"area_id":%q,"address":"Jl. Kopi 1, Cilandak"},"packaging_tare_g":%d,"box_dims":{"length_cm":20,"width_cm":15,"height_cm":10}}`, originArea, tare)
	if rec := e.put(t, body); rec.Code != 200 {
		t.Fatalf("seed settings: %d %s", rec.Code, rec.Body)
	}
	p, err := e.cat.CreateProduct(t.Context(), catalog.Fields{
		Slug: "guji", Name: "Guji", Type: "FILTER", Series: "DAILY", Origin: "Guji", Process: "Washed", RoastLevel: "Light", TastingNotes: "Jasmine", IsActive: true,
	}, []catalog.VariantInput{{WeightG: 100, PriceIDR: 65000}, {WeightG: 200, PriceIDR: 120000}})
	if err != nil {
		t.Fatal(err)
	}
	var s stock
	for _, v := range p.Variants {
		if v.WeightG == 100 {
			s.v100 = v.ID
		} else {
			s.v200 = v.ID
		}
	}
	return s
}

func (e senv) rates(t *testing.T, body string) (int, rateRes, string) {
	t.Helper()
	rec := e.do("POST", "/api/shipping/rates", body, nil, nil)
	var r rateRes
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code, r, rec.Body.String()
}

func ratesBody(dest string, coord bool, items ...string) string {
	b := fmt.Sprintf(`{"destination_area_id":%q,"items":[%s]`, dest, strings.Join(items, ","))
	if coord {
		b += `,"dest_lat":-6.2297,"dest_lng":106.8261`
	}
	return b + "}"
}

func item(id uuid.UUID, qty int) string { return fmt.Sprintf(`{"variant_id":%q,"qty":%d}`, id, qty) }

func TestShippingAreas(t *testing.T) { // SHP-02
	e := newSEnv(t, sopts{})
	t.Run("[SHP-02] a query of three characters returns matching areas without a session", func(t *testing.T) {
		rec := e.do("GET", "/api/shipping/areas?q=cil", "", nil, nil)
		if rec.Code != 200 {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		var r struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &r)
		found := false
		for _, a := range r.Items {
			found = found || a.ID == originArea
		}
		if !found || len(r.Items) > 20 {
			t.Fatalf("items = %+v", r.Items)
		}
	})
	t.Run("[SHP-02] fewer than three characters, blank, or missing q are 400 and never reach the provider", func(t *testing.T) {
		for _, q := range []string{"?q=ci", "?q=%20%20%20", "?q=", "?q=%20c%20", ""} {
			rec := e.do("GET", "/api/shipping/areas"+q, "", nil, nil)
			if rec.Code != 400 {
				t.Fatalf("q %q: status %d", q, rec.Code)
			}
		}
		if n := e.rec.Provider.(*shipping.FakeProvider).AreaCalls(); n != 1 {
			t.Fatalf("provider saw %d area searches, want only the valid one", n)
		}
	})
	t.Run("[SHP-02] a query over 100 characters is 400", func(t *testing.T) {
		if rec := e.do("GET", "/api/shipping/areas?q="+strings.Repeat("a", 101), "", nil, nil); rec.Code != 400 {
			t.Fatalf("status %d", rec.Code)
		}
		if rec := e.do("GET", "/api/shipping/areas?q="+strings.Repeat("a", 100), "", nil, nil); rec.Code != 200 {
			t.Fatalf("100 chars: status %d", rec.Code)
		}
	})
	t.Run("[SHP-02] the endpoint is rate limited per client", func(t *testing.T) {
		e := newSEnv(t, sopts{})
		var last int
		first429 := 0
		for i := 1; i <= 60; i++ {
			last = e.do("GET", "/api/shipping/areas?q=jak", "", nil, nil).Code
			if last == 429 && first429 == 0 {
				first429 = i
			}
		}
		if first429 != 31 {
			t.Fatalf("first 429 at request %d, want 31 (limit 30 per minute)", first429)
		}
		e.clk.Advance(61 * time.Second)
		if code := e.do("GET", "/api/shipping/areas?q=jak", "", nil, nil).Code; code != 200 {
			t.Fatalf("after the window: %d", code)
		}
	})
	t.Run("[SHP-06] provider failure is a clear 503, not a hang or a 500", func(t *testing.T) {
		bad, _ := shipping.NewFakeProvider(shipping.FakeWithError(errors.New("boom")))
		e := newSEnv(t, sopts{provider: bad})
		rec := e.do("GET", "/api/shipping/areas?q=jak", "", nil, nil)
		if rec.Code != 503 || errCode(t, rec) != "shipping_unavailable" {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
	})
}

func TestShippingRates(t *testing.T) { // SHP-03
	e := newSEnv(t, sopts{})
	s := seedShop(t, e, 100)

	t.Run("[SHP-03] weight is the sum of grams x qty plus the packaging tare, sent to the provider", func(t *testing.T) {
		code, r, body := e.rates(t, ratesBody(destBandung, false, item(s.v100, 2), item(s.v200, 1)))
		if code != 200 {
			t.Fatalf("status %d %s", code, body)
		}
		if r.TotalWeight != 500 { // 2x100 + 200 + 100 tare
			t.Fatalf("total_weight_g = %d, want 500", r.TotalWeight)
		}
		calls := e.rec.calls()
		if len(calls) != 1 || calls[0].WeightG != 500 || calls[0].OriginAreaID != originArea || calls[0].DestAreaID != destBandung {
			t.Fatalf("provider input = %+v", calls)
		}
		if d := calls[0].Dims; d == nil || d.LengthCM != 20 || d.WidthCM != 15 || d.HeightCM != 10 {
			t.Fatalf("box dims not sent: %+v", calls[0].Dims)
		}
		if len(r.Rates) == 0 {
			t.Fatal("no rates")
		}
	})
	t.Run("[SHP-03] tare 0 is honoured and a changed tare applies at once", func(t *testing.T) {
		if rec := e.put(t, `{"packaging_tare_g":0}`); rec.Code != 200 {
			t.Fatal(rec.Body)
		}
		_, r, _ := e.rates(t, ratesBody(destBandung, false, item(s.v100, 1)))
		if r.TotalWeight != 100 {
			t.Fatalf("total_weight_g = %d, want 100", r.TotalWeight)
		}
		_ = e.put(t, `{"packaging_tare_g":100}`)
	})
	t.Run("[SHP-10] INSTANT rates need a destination coordinate", func(t *testing.T) {
		_, r, _ := e.rates(t, ratesBody(destTebet, false, item(s.v100, 1)))
		for _, x := range r.Rates {
			if x.Class == "INSTANT" {
				t.Fatalf("instant rate without coordinates: %+v", x)
			}
		}
		if len(r.Rates) == 0 {
			t.Fatal("regular rates missing")
		}
		_, r, _ = e.rates(t, ratesBody(destTebet, true, item(s.v100, 1)))
		var instant, regular int
		for _, x := range r.Rates {
			if x.Class == "INSTANT" {
				instant++
				if x.CostIDR%1000 != 0 {
					t.Errorf("instant cost %d is not rounded to the 1000 step (SHP-14)", x.CostIDR)
				}
			} else {
				regular++
			}
		}
		if instant == 0 || regular == 0 {
			t.Fatalf("with coordinates want instant and regular, got %+v", r.Rates)
		}
		calls := e.rec.calls()
		if last := calls[len(calls)-1]; last.DestCoord == nil {
			t.Fatal("coordinate not forwarded to the provider")
		}
	})
	t.Run("[SHP-11][SHP-16] est_ship_date follows the class promise and the clock", func(t *testing.T) {
		// Monday 10:00 Jakarta: inside both windows, so everything ships today.
		_, r, _ := e.rates(t, ratesBody(destTebet, true, item(s.v100, 1)))
		for _, x := range r.Rates {
			if x.EstShipDate != "2026-12-21" {
				t.Fatalf("%s est_ship_date = %s, want 2026-12-21", x.Class, x.EstShipDate)
			}
		}
		// 14:30 Jakarta: past the instant window (14:00) but before the regular cut-off (15:00).
		e.clk.Set(time.Date(2026, 12, 21, 7, 30, 0, 0, time.UTC))
		_, r, _ = e.rates(t, ratesBody(destTebet, true, item(s.v100, 1)))
		for _, x := range r.Rates {
			want := map[string]string{"INSTANT": "2026-12-22", "REGULAR": "2026-12-21"}[x.Class]
			if x.EstShipDate != want {
				t.Fatalf("14:30: %s est_ship_date = %s, want %s", x.Class, x.EstShipDate, want)
			}
		}
		// Saturday 16:00: next ship day skips Sunday.
		e.clk.Set(time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC))
		_, r, _ = e.rates(t, ratesBody(destTebet, true, item(s.v100, 1)))
		for _, x := range r.Rates {
			if x.EstShipDate != "2026-12-28" {
				t.Fatalf("Saturday evening: %s est_ship_date = %s, want Monday 2026-12-28", x.Class, x.EstShipDate)
			}
		}
		e.clk.Set(time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC))
	})
	t.Run("[SHP-05] regular rates are cached, using the TTL from settings", func(t *testing.T) {
		e := newSEnv(t, sopts{})
		s := seedShop(t, e, 100)
		before := len(e.rec.calls())
		body := ratesBody(destBandung, false, item(s.v100, 1))
		e.rates(t, body)
		e.rates(t, body)
		if n := len(e.rec.calls()) - before; n != 1 {
			t.Fatalf("provider called %d times for two identical requests, want 1", n)
		}
		e.clk.Advance(6*time.Hour + time.Minute) // default rate_cache_ttl_h = 6
		e.rates(t, body)
		if n := len(e.rec.calls()) - before; n != 2 {
			t.Fatalf("provider called %d times after the TTL, want 2", n)
		}
	})
}

func TestShippingRatesFallback(t *testing.T) { // SHP-06
	down, _ := shipping.NewFakeProvider(shipping.FakeWithError(errors.New("boom")))
	e := newSEnv(t, sopts{provider: down})
	s := seedShop(t, e, 100)
	body := ratesBody(destBandung, false, item(s.v100, 1))

	t.Run("[SHP-06] provider failure with the flat fallback off asks for manual confirmation", func(t *testing.T) {
		code, r, raw := e.rates(t, body)
		if code != 200 || !r.NeedManual || len(r.Rates) != 0 || r.TotalWeight != 200 {
			t.Fatalf("code %d, res %+v, body %s", code, r, raw)
		}
		if !strings.Contains(raw, `"rates":[]`) {
			t.Fatalf("rates must be an empty array, not null: %s", raw)
		}
	})
	t.Run("[SHP-06] provider failure with the flat fallback on returns one flagged flat rate", func(t *testing.T) {
		if rec := e.put(t, `{"flat_rate_fallback":{"enabled":true,"cost_idr":25000,"label":"Flat Jawa"}}`); rec.Code != 200 {
			t.Fatal(rec.Body)
		}
		code, r, raw := e.rates(t, body)
		if code != 200 || r.NeedManual || len(r.Rates) != 1 {
			t.Fatalf("code %d res %+v %s", code, r, raw)
		}
		x := r.Rates[0]
		if x.CostIDR != 25000 || !x.IsFallback || x.Class != "REGULAR" || x.EstShipDate != "2026-12-21" {
			t.Fatalf("flat rate = %+v", x)
		}
	})
	t.Run("[SHP-06] a disabled flat rate is not used even when it has a cost", func(t *testing.T) {
		_ = e.put(t, `{"flat_rate_fallback":{"enabled":false,"cost_idr":25000,"label":"Flat Jawa"}}`)
		_, r, _ := e.rates(t, body)
		if !r.NeedManual || len(r.Rates) != 0 {
			t.Fatalf("res %+v", r)
		}
	})
	t.Run("[SHP-06] no origin configured degrades to the flat rate or manual confirmation, not an error", func(t *testing.T) {
		e := newSEnv(t, sopts{})
		p, _ := e.cat.CreateProduct(t.Context(), catalog.Fields{Slug: "x", Name: "X", Type: "FILTER", Series: "DAILY", Origin: "a", Process: "b", RoastLevel: "c", TastingNotes: "d", IsActive: true},
			[]catalog.VariantInput{{WeightG: 100, PriceIDR: 1000}})
		code, r, _ := e.rates(t, ratesBody(destBandung, false, item(p.Variants[0].ID, 1)))
		if code != 200 || !r.NeedManual {
			t.Fatalf("code %d res %+v", code, r)
		}
		_ = e.put(t, `{"flat_rate_fallback":{"enabled":true,"cost_idr":30000,"label":"Flat"}}`)
		_, r, _ = e.rates(t, ratesBody(destBandung, false, item(p.Variants[0].ID, 1)))
		if len(r.Rates) != 1 || !r.Rates[0].IsFallback {
			t.Fatalf("res %+v", r)
		}
		if n := len(e.rec.calls()); n != 0 {
			t.Fatalf("provider called %d times without an origin", n)
		}
	})
}

func TestShippingRatesValidation(t *testing.T) { // CHK-02
	e := newSEnv(t, sopts{})
	s := seedShop(t, e, 100)
	inactive, archived := mustVariant(t, e, "inactive", false, false), mustVariant(t, e, "archived", true, true)
	ghost := uuid.New()

	cases := map[string]string{
		"qty 0":                             ratesBody(destBandung, false, item(s.v100, 0)),
		"qty negative":                      ratesBody(destBandung, false, item(s.v100, -1)),
		"qty 21":                            ratesBody(destBandung, false, item(s.v100, 21)),
		"same variant twice over the limit": ratesBody(destBandung, false, item(s.v100, 12), item(s.v100, 12)),
		"no items":                          ratesBody(destBandung, false),
		"21 lines":                          ratesBody(destBandung, false, strings.Split(strings.Repeat(item(s.v100, 1)+"|", 21), "|")[:21]...),
		"unknown variant":                   ratesBody(destBandung, false, item(ghost, 1)),
		"inactive variant":                  ratesBody(destBandung, false, item(inactive, 1)),
		"archived product":                  ratesBody(destBandung, false, item(archived, 1)),
		"variant not a uuid":                `{"destination_area_id":"` + destBandung + `","items":[{"variant_id":"abc","qty":1}]}`,
		"blank destination":                 ratesBody("", false, item(s.v100, 1)),
		"lat without lng":                   `{"destination_area_id":"` + destBandung + `","dest_lat":-6.2,"items":[` + item(s.v100, 1) + `]}`,
		"lat out of range":                  `{"destination_area_id":"` + destBandung + `","dest_lat":-91,"dest_lng":106.8,"items":[` + item(s.v100, 1) + `]}`,
		"lng out of range":                  `{"destination_area_id":"` + destBandung + `","dest_lat":-6.2,"dest_lng":181,"items":[` + item(s.v100, 1) + `]}`,
		"malformed body":                    `{"items":`,
	}
	for name, body := range cases {
		t.Run("[CHK-02] "+name+" is 400", func(t *testing.T) {
			before := len(e.rec.calls())
			code, _, raw := e.rates(t, body)
			if code != 400 {
				t.Fatalf("status %d %s", code, raw)
			}
			if len(e.rec.calls()) != before {
				t.Fatal("invalid request reached the provider")
			}
		})
	}
	t.Run("[CHK-02] boundaries: qty 1 and qty 20 are accepted, and the same variant on two lines is summed", func(t *testing.T) {
		for _, q := range []int{1, 20} {
			if code, _, raw := e.rates(t, ratesBody(destBandung, false, item(s.v100, q))); code != 200 {
				t.Fatalf("qty %d: %d %s", q, code, raw)
			}
		}
		_, r, _ := e.rates(t, ratesBody(destBandung, false, item(s.v100, 2), item(s.v100, 3)))
		if r.TotalWeight != 600 {
			t.Fatalf("5 x 100 g + 100 tare = 600, got %d", r.TotalWeight)
		}
	})
	t.Run("[SHP-02] rates are rate limited per client", func(t *testing.T) {
		e := newSEnv(t, sopts{})
		s := seedShop(t, e, 100)
		first429 := 0
		for i := 1; i <= 80 && first429 == 0; i++ {
			if code, _, _ := e.rates(t, ratesBody(destBandung, false, item(s.v100, 1))); code == 429 {
				first429 = i
			}
		}
		if first429 != 61 {
			t.Fatalf("first 429 at %d, want 61 (limit 60 per minute)", first429)
		}
	})
}

func mustVariant(t *testing.T, e senv, slug string, active, archived bool) uuid.UUID {
	t.Helper()
	f := catalog.Fields{Slug: slug, Name: slug, Type: "FILTER", Series: "DAILY", Origin: "a", Process: "b", RoastLevel: "c", TastingNotes: "d", IsActive: true, IsArchived: archived}
	p, err := e.cat.CreateProduct(t.Context(), f, []catalog.VariantInput{{WeightG: 100, PriceIDR: 1000}})
	if err != nil {
		t.Fatal(err)
	}
	if !active {
		off := false
		if _, err := e.cat.UpdateVariant(t.Context(), p.Variants[0].ID, catalog.VariantUpdate{IsActive: &off}); err != nil {
			t.Fatal(err)
		}
	}
	return p.Variants[0].ID
}
