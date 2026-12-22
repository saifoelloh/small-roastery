package shipping_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"testing"

	"smallroastery/internal/shipping"
)

func TestFakeAreas_SHP02(t *testing.T) {
	f, err := shipping.NewFakeProvider()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	all, err := f.SearchAreas(ctx, "")
	if err != nil || len(all) < 15 {
		t.Fatalf("want >= 15 areas for empty query, got %d, %v", len(all), err)
	}
	for _, a := range all {
		if a.ID == "" || a.Name == "" || a.PostalCode == "" || a.City == "" || a.Province == "" {
			t.Errorf("incomplete area: %+v", a)
		}
	}

	byName, _ := f.SearchAreas(ctx, "COBLONG")
	if len(byName) != 1 || byName[0].ID != destBDG || byName[0].City != "Bandung" || byName[0].Province != "Jawa Barat" {
		t.Fatalf("by name: %+v", byName)
	}
	byPostal, _ := f.SearchAreas(ctx, "60281")
	if len(byPostal) != 1 || byPostal[0].ID != destSBY {
		t.Fatalf("by postal: %+v", byPostal)
	}
	none, err := f.SearchAreas(ctx, "zzzz-not-a-place")
	if err != nil || len(none) != 0 {
		t.Fatalf("no match should be empty without error: %+v, %v", none, err)
	}
	again, _ := f.SearchAreas(ctx, "COBLONG")
	if !slices.Equal(again, byName) {
		t.Fatal("not deterministic")
	}
}

func TestFakeRates_SHP01(t *testing.T) {
	f, _ := shipping.NewFakeProvider()
	ctx := context.Background()

	rs, err := f.GetRates(ctx, in(destBDG, 1000, nil))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, r := range rs {
		names[r.Courier] = true
		if r.Class != shipping.ClassRegular || r.CostIDR <= 0 || r.ETDText == "" || r.Service == "" || r.IsFallback {
			t.Errorf("bad rate: %+v", r)
		}
		if r.CostIDR%100 != 0 {
			t.Errorf("fake cost not rounded to 100: %+v", r)
		}
	}
	for _, c := range []string{"JNE", "SiCepat", "J&T"} {
		if !names[c] {
			t.Errorf("missing courier %s in %v", c, names)
		}
	}

	cost := func(dest string, w int, courier string) int64 {
		rs, err := f.GetRates(ctx, in(dest, w, nil))
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rs {
			if r.Courier == courier {
				return r.CostIDR
			}
		}
		t.Fatalf("courier %s not found", courier)
		return 0
	}
	if !(cost(destBDG, 3000, "JNE") > cost(destBDG, 1000, "JNE")) {
		t.Error("heavier parcel must cost more")
	}
	if !(cost(destSBY, 1000, "JNE") > cost(destBDG, 1000, "JNE")) {
		t.Error("farther destination must cost more")
	}
	if cost(destBDG, 1001, "JNE") != cost(destBDG, 2000, "JNE") {
		t.Error("weight is billed per started kilogram")
	}

	// Exact values: (base + per_kg*ceil(kg)) * (300+km) / 300 rounded up to 100, km = round(haversine
	// from Cilandak): BDG 112 km, SBY 666 km, Tebet 9 km (computed independently of the Go code).
	for _, g := range []struct {
		dest    string
		w       int
		courier string
		want    int64
	}{
		{destBDG, 1000, "JNE", 19300}, {destBDG, 1000, "SiCepat", 18600}, {destBDG, 1000, "J&T", 18900},
		{destSBY, 1000, "JNE", 45100}, {destSBY, 1000, "SiCepat", 43500},
		{"FAKE-JKT-TEBET", 2500, "JNE", 28900}, {"FAKE-JKT-TEBET", 2500, "J&T", 29000},
	} {
		if got := cost(g.dest, g.w, g.courier); got != g.want {
			t.Errorf("%s %dg %s = %d, want %d", g.dest, g.w, g.courier, got, g.want)
		}
	}

	if _, err := f.GetRates(ctx, in("NOPE", 1000, nil)); !errors.Is(err, shipping.ErrUnknownArea) {
		t.Errorf("unknown dest: %v", err)
	}
	if _, err := f.GetRates(ctx, shipping.RateInput{OriginAreaID: "NOPE", DestAreaID: destBDG, WeightG: 1000}); !errors.Is(err, shipping.ErrUnknownArea) {
		t.Errorf("unknown origin: %v", err)
	}
}

func TestFakeInstant_SHP10(t *testing.T) {
	f, _ := shipping.NewFakeProvider()
	ctx := context.Background()

	rs, _ := f.GetRates(ctx, in("FAKE-JKT-TEBET", 1000, nearCoord))
	inst := classes(rs, shipping.ClassInstant)
	if len(inst) != 2 {
		t.Fatalf("want Gojek+Grab, got %+v", inst)
	}
	for _, r := range inst {
		if (r.Courier != "Gojek" && r.Courier != "Grab") || r.CostIDR <= 0 || r.ETDText == "" {
			t.Errorf("bad instant rate %+v", r)
		}
	}

	// exact: base + per_km*ceil(km) from Cilandak; 3.50 km -> 4, 9.36 km -> 10
	for _, g := range []struct {
		c           *shipping.Coord
		gojek, grab int64
	}{
		{nearCoord, 18000, 18300}, {&shipping.Coord{Lat: -6.2275, Lng: 106.854}, 33000, 34500},
	} {
		got := map[string]int64{}
		rs, _ = f.GetRates(ctx, in("FAKE-JKT-TEBET", 1000, g.c))
		for _, r := range classes(rs, shipping.ClassInstant) {
			got[r.Courier] = r.CostIDR
		}
		if got["Gojek"] != g.gojek || got["Grab"] != g.grab {
			t.Errorf("instant at %+v = %v, want Gojek %d Grab %d", *g.c, got, g.gojek, g.grab)
		}
	}

	// weight limit is inclusive: 20 kg gets instant, 20.001 kg does not
	rs, _ = f.GetRates(ctx, in("FAKE-JKT-TEBET", 20000, nearCoord))
	if len(classes(rs, shipping.ClassInstant)) != 2 {
		t.Error("instant missing at exactly 20 kg")
	}
	rs, _ = f.GetRates(ctx, in("FAKE-JKT-TEBET", 20001, nearCoord))
	if len(classes(rs, shipping.ClassInstant)) != 0 {
		t.Error("instant offered above 20 kg")
	}

	// negative: no coordinate
	rs, _ = f.GetRates(ctx, in("FAKE-JKT-TEBET", 1000, nil))
	if len(classes(rs, shipping.ClassInstant)) != 0 {
		t.Error("instant without coordinate")
	}
	// negative: pin far from origin (Surabaya)
	rs, _ = f.GetRates(ctx, in(destSBY, 1000, &shipping.Coord{Lat: -7.29, Lng: 112.75}))
	if len(classes(rs, shipping.ClassInstant)) != 0 {
		t.Error("instant across islands/cities")
	}
	// negative: too heavy
	rs, _ = f.GetRates(ctx, in("FAKE-JKT-TEBET", 25000, nearCoord))
	if len(classes(rs, shipping.ClassInstant)) != 0 {
		t.Error("instant for 25 kg")
	}
}

func TestFakeModes(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("boom")
	f, _ := shipping.NewFakeProvider(shipping.FakeWithError(boom))
	if _, err := f.GetRates(ctx, in(destBDG, 1000, nil)); !errors.Is(err, boom) {
		t.Errorf("rates err = %v", err)
	}
	if _, err := f.SearchAreas(ctx, "x"); !errors.Is(err, boom) {
		t.Errorf("areas err = %v", err)
	}
	if f.RateCalls() != 1 || f.AreaCalls() != 1 {
		t.Errorf("calls = %d/%d", f.RateCalls(), f.AreaCalls())
	}
}

// The fixture is a trimmed sample of the public Biteship /v1/rates/couriers response shape.
func TestBiteshipWireSample_SHP01(t *testing.T) {
	raw, err := os.ReadFile("testdata/rates_couriers_sample.json")
	if err != nil {
		t.Fatal(err)
	}
	rs, err := shipping.ParseBiteshipRates(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 3 {
		t.Fatalf("got %+v", rs)
	}
	if rs[0].Courier != "JNE" || rs[0].Class != shipping.ClassRegular || rs[0].CostIDR != 11000 || rs[0].ETDText != "2 - 3 days" {
		t.Errorf("jne: %+v", rs[0])
	}
	if rs[1].Courier != "GRAB" || rs[1].Class != shipping.ClassInstant || rs[1].CostIDR != 11000 || rs[1].ETDText != "1 - 3 Hours" {
		t.Errorf("grab: %+v", rs[1])
	}
	if rs[2].Class != shipping.ClassRegular {
		t.Errorf("ninja: %+v", rs[2])
	}
	if _, err := shipping.ParseBiteshipRates([]byte("{not json")); err == nil {
		t.Error("invalid JSON must error")
	}

	// either `type` or `service_type` alone marks an instant courier (SHP-10)
	cls, err := shipping.ParseBiteshipRates([]byte(`{"pricing":[
		{"courier_name":"A","type":"instant","service_type":"standard","price":1},
		{"courier_name":"B","type":"reg","service_type":"same_day","price":1},
		{"courier_name":"C","type":"reg","service_type":"standard","price":1}]}`))
	if err != nil || len(cls) != 3 || cls[0].Class != shipping.ClassInstant || cls[1].Class != shipping.ClassInstant || cls[2].Class != shipping.ClassRegular {
		t.Errorf("class mapping: %+v, %v", cls, err)
	}

	var envelope struct {
		Success bool `json:"success"`
		Object  string
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.Success {
		t.Fatalf("fixture envelope: %v %+v", err, envelope)
	}
}
