package shipping

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

//go:embed testdata/areas.json
var areasFixture []byte

//go:embed testdata/tariffs.json
var tariffsFixture []byte

const (
	fakeInstantMaxKm = 40
	fakeInstantMaxG  = 20000
)

type tariff struct {
	wireCourier
	Base  int64 `json:"base"`
	PerKg int64 `json:"per_kg"`
	PerKm int64 `json:"per_km"`
}

// FakeProvider is a deterministic Provider backed by fixtures shaped like
// Biteship's /v1/maps/areas and /v1/rates/couriers responses.
type FakeProvider struct {
	areas   []wireArea
	regular []tariff
	instant []tariff
	err     error
	delay   time.Duration
	hang    bool
	rateN   atomic.Int64
	areaN   atomic.Int64
}

type FakeOption func(*FakeProvider)

// FakeWithError makes every call fail with err.
func FakeWithError(err error) FakeOption { return func(f *FakeProvider) { f.err = err } }

// FakeWithDelay makes every call wait d (or until ctx ends) before answering.
func FakeWithDelay(d time.Duration) FakeOption { return func(f *FakeProvider) { f.delay = d } }

// FakeWithHang makes every call block until ctx ends.
func FakeWithHang() FakeOption { return func(f *FakeProvider) { f.hang = true } }

func NewFakeProvider(opts ...FakeOption) (*FakeProvider, error) {
	var a wireAreas
	if err := json.Unmarshal(areasFixture, &a); err != nil {
		return nil, fmt.Errorf("load areas fixture: %w", err)
	}
	var t struct {
		Regular []tariff `json:"regular"`
		Instant []tariff `json:"instant"`
	}
	if err := json.Unmarshal(tariffsFixture, &t); err != nil {
		return nil, fmt.Errorf("load tariffs fixture: %w", err)
	}
	f := &FakeProvider{areas: a.Areas, regular: t.Regular, instant: t.Instant}
	for _, o := range opts {
		o(f)
	}
	return f, nil
}

func (f *FakeProvider) RateCalls() int { return int(f.rateN.Load()) }
func (f *FakeProvider) AreaCalls() int { return int(f.areaN.Load()) }

func (f *FakeProvider) gate(ctx context.Context) error {
	if f.hang {
		<-ctx.Done()
		return ctx.Err()
	}
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return f.err
}

func (f *FakeProvider) SearchAreas(ctx context.Context, query string) ([]Area, error) {
	f.areaN.Add(1)
	if err := f.gate(ctx); err != nil {
		return nil, err
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var out []Area
	for _, a := range f.areas {
		if q == "" || strings.Contains(strings.ToLower(a.Name), q) || strings.Contains(strconv.Itoa(a.PostalCode), q) {
			out = append(out, Area{ID: a.ID, Name: a.Name, PostalCode: strconv.Itoa(a.PostalCode), City: a.Level2, Province: a.Level1})
		}
	}
	return out, nil
}

func (f *FakeProvider) area(id string) (wireArea, error) {
	for _, a := range f.areas {
		if a.ID == id {
			return a, nil
		}
	}
	return wireArea{}, fmt.Errorf("area %q: %w", id, ErrUnknownArea)
}

func haversineKm(lat1, lng1, lat2, lng2 float64) float64 {
	const r = 6371.0
	rad := math.Pi / 180
	dLat, dLng := (lat2-lat1)*rad, (lng2-lng1)*rad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * r * math.Asin(math.Sqrt(a))
}

func roundUp100(v int64) int64 { return (v + 99) / 100 * 100 }

func (f *FakeProvider) GetRates(ctx context.Context, in RateInput) ([]Rate, error) {
	f.rateN.Add(1)
	if err := f.gate(ctx); err != nil {
		return nil, err
	}
	o, err := f.area(in.OriginAreaID)
	if err != nil {
		return nil, err
	}
	d, err := f.area(in.DestAreaID)
	if err != nil {
		return nil, err
	}
	km := int64(math.Round(haversineKm(o.Lat, o.Lng, d.Lat, d.Lng)))
	kg := int64((in.WeightG + 999) / 1000)

	var resp wireRates
	for _, t := range f.regular {
		c := t.wireCourier
		c.Price = roundUp100((t.Base + t.PerKg*kg) * (300 + km) / 300)
		resp.Pricing = append(resp.Pricing, c)
	}
	if in.DestCoord != nil && in.WeightG <= fakeInstantMaxG {
		ikm := haversineKm(o.Lat, o.Lng, in.DestCoord.Lat, in.DestCoord.Lng)
		if ikm <= fakeInstantMaxKm {
			for _, t := range f.instant {
				c := t.wireCourier
				c.Price = roundUp100(t.Base + t.PerKm*int64(math.Ceil(ikm)))
				resp.Pricing = append(resp.Pricing, c)
			}
		}
	}
	raw, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("encode fake rates: %w", err)
	}
	return ParseBiteshipRates(raw)
}
