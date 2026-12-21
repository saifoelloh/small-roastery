package shipping_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"smallroastery/internal/clock"
	"smallroastery/internal/shipping"
)

const (
	originID  = "FAKE-JKT-CILANDAK"
	destBDG   = "FAKE-BDG-COBLONG"
	destSBY   = "FAKE-SBY-GUBENG"
	margin    = 300 * time.Millisecond
	cacheTTL  = 6 * time.Hour
	flatCost  = int64(25000)
	roundStep = int64(1000)
)

var nearCoord = &shipping.Coord{Lat: -6.26, Lng: 106.80}

type stubProvider struct {
	mu        sync.Mutex
	rates     []shipping.Rate
	err       error
	delay     time.Duration
	ignoreCtx bool
	calls     int
}

func (s *stubProvider) SearchAreas(ctx context.Context, q string) ([]shipping.Area, error) {
	return nil, s.err
}

func (s *stubProvider) GetRates(ctx context.Context, in shipping.RateInput) ([]shipping.Rate, error) {
	s.mu.Lock()
	s.calls++
	err, rates, delay := s.err, s.rates, s.delay
	s.mu.Unlock()
	if delay > 0 {
		if s.ignoreCtx {
			time.Sleep(delay)
		} else {
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	return rates, err
}

func (s *stubProvider) set(err error, rates []shipping.Rate) {
	s.mu.Lock()
	s.err, s.rates = err, rates
	s.mu.Unlock()
}

type env struct {
	svc   *shipping.Service
	fake  *shipping.FakeProvider
	clk   *clock.Fake
	cache *shipping.MemoryCache
}

func newEnv(t *testing.T, fakeOpts []shipping.FakeOption, mod func(*shipping.Config)) *env {
	t.Helper()
	fp, err := shipping.NewFakeProvider(fakeOpts...)
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewFake(time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC))
	cache := shipping.NewMemoryCache(clk)
	cfg := shipping.Config{
		Provider: fp, Fallback: shipping.NewFlatRateProvider(flatCost), Cache: cache,
		Timeout: 100 * time.Millisecond, CacheTTL: cacheTTL, InstantRounding: roundStep,
	}
	if mod != nil {
		mod(&cfg)
	}
	svc, err := shipping.NewService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return &env{svc: svc, fake: fp, clk: clk, cache: cache}
}

func in(dest string, w int, c *shipping.Coord) shipping.RateInput {
	return shipping.RateInput{OriginAreaID: originID, DestAreaID: dest, WeightG: w, DestCoord: c}
}

func classes(rs []shipping.Rate, c shipping.Class) []shipping.Rate {
	var out []shipping.Rate
	for _, r := range rs {
		if r.Class == c {
			out = append(out, r)
		}
	}
	return out
}

func TestRateCache_SHP05(t *testing.T) {
	ctx := context.Background()

	t.Run("second identical call is served from cache", func(t *testing.T) {
		e := newEnv(t, nil, nil)
		r1, err := e.svc.Rates(ctx, in(destBDG, 1200, nil))
		if err != nil || len(r1.Rates) == 0 || r1.CacheHit {
			t.Fatalf("first call: %+v, %v", r1, err)
		}
		r2, err := e.svc.Rates(ctx, in(destBDG, 1200, nil))
		if err != nil || !r2.CacheHit {
			t.Fatalf("second call not a hit: %+v, %v", r2, err)
		}
		if e.fake.RateCalls() != 1 {
			t.Fatalf("provider calls = %d, want 1", e.fake.RateCalls())
		}
		if len(r2.Rates) != len(r1.Rates) || r2.Rates[0] != r1.Rates[0] {
			t.Fatalf("cached rates differ: %v vs %v", r2.Rates, r1.Rates)
		}
	})

	t.Run("different weight, destination or origin is a miss", func(t *testing.T) {
		e := newEnv(t, nil, nil)
		for _, ri := range []shipping.RateInput{
			in(destBDG, 1200, nil), in(destBDG, 1300, nil), in(destSBY, 1200, nil),
			{OriginAreaID: "FAKE-BDG-COBLONG", DestAreaID: destSBY, WeightG: 1200},
		} {
			if _, err := e.svc.Rates(ctx, ri); err != nil {
				t.Fatal(err)
			}
		}
		if e.fake.RateCalls() != 4 {
			t.Fatalf("provider calls = %d, want 4 (all distinct keys)", e.fake.RateCalls())
		}
	})

	t.Run("hit until TTL, miss exactly at TTL", func(t *testing.T) {
		e := newEnv(t, nil, nil)
		if _, err := e.svc.Rates(ctx, in(destBDG, 1000, nil)); err != nil {
			t.Fatal(err)
		}
		e.clk.Advance(cacheTTL - time.Nanosecond)
		if r, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil)); !r.CacheHit {
			t.Fatal("expected hit just before TTL")
		}
		e.clk.Advance(time.Nanosecond)
		r, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if r.CacheHit {
			t.Fatal("expected miss at TTL")
		}
		if e.fake.RateCalls() != 2 {
			t.Fatalf("provider calls = %d, want 2", e.fake.RateCalls())
		}
	})

	t.Run("zero TTL disables caching", func(t *testing.T) {
		e := newEnv(t, nil, func(c *shipping.Config) { c.CacheTTL = 0 })
		e.svc.Rates(ctx, in(destBDG, 1000, nil))
		e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if e.fake.RateCalls() != 2 {
			t.Fatalf("provider calls = %d, want 2", e.fake.RateCalls())
		}
	})

	t.Run("cached slice is not aliased to callers", func(t *testing.T) {
		e := newEnv(t, nil, nil)
		r1, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		want := r1.Rates[0].CostIDR
		r1.Rates[0].CostIDR = 1
		r2, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if r2.Rates[0].CostIDR != want {
			t.Fatalf("cache mutated by caller: %d", r2.Rates[0].CostIDR)
		}
	})

	t.Run("fallback result is never cached", func(t *testing.T) {
		sp := &stubProvider{err: errors.New("boom")}
		e := newEnv(t, nil, func(c *shipping.Config) { c.Provider = sp })
		r, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if len(r.Rates) != 1 || !r.Rates[0].IsFallback {
			t.Fatalf("expected fallback, got %+v", r)
		}
		sp.set(nil, []shipping.Rate{{Courier: "JNE", Service: "REG", Class: shipping.ClassRegular, CostIDR: 18000}})
		r, _ = e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if r.CacheHit || len(r.Rates) != 1 || r.Rates[0].IsFallback || r.Rates[0].CostIDR != 18000 {
			t.Fatalf("recovered provider result expected, got %+v", r)
		}
	})
}

func TestInstantNotCached_SHP10(t *testing.T) {
	ctx := context.Background()

	t.Run("instant is fetched live every time", func(t *testing.T) {
		e2 := newEnv(t, nil, nil)
		var last shipping.Result
		for range 3 {
			var err error
			last, err = e2.svc.Rates(ctx, in("FAKE-JKT-TEBET", 1000, nearCoord))
			if err != nil {
				t.Fatal(err)
			}
			if len(classes(last.Rates, shipping.ClassInstant)) == 0 {
				t.Fatalf("expected instant rates with coordinate: %+v", last.Rates)
			}
		}
		if e2.fake.RateCalls() != 3 {
			t.Fatalf("provider calls = %d, want 3 (instant must not be cached)", e2.fake.RateCalls())
		}
	})

	t.Run("cache entry holds regular rates only", func(t *testing.T) {
		e := newEnv(t, nil, nil)
		if _, err := e.svc.Rates(ctx, in("FAKE-JKT-TEBET", 1000, nearCoord)); err != nil {
			t.Fatal(err)
		}
		got, ok, err := e.cache.Get(ctx, shipping.CacheKey(in("FAKE-JKT-TEBET", 1000, nil)))
		if err != nil || !ok || len(got) == 0 {
			t.Fatalf("regular rates should be cached: %v %v %v", got, ok, err)
		}
		if len(classes(got, shipping.ClassInstant)) != 0 {
			t.Fatalf("instant rates leaked into cache: %+v", got)
		}
	})

	t.Run("cached regular + live instant when coordinate is added", func(t *testing.T) {
		e := newEnv(t, nil, nil)
		r1, _ := e.svc.Rates(ctx, in("FAKE-JKT-TEBET", 1000, nil))
		if len(classes(r1.Rates, shipping.ClassInstant)) != 0 {
			t.Fatal("no instant without coordinate")
		}
		r2, err := e.svc.Rates(ctx, in("FAKE-JKT-TEBET", 1000, nearCoord))
		if err != nil {
			t.Fatal(err)
		}
		if e.fake.RateCalls() != 2 {
			t.Fatalf("provider calls = %d, want 2 (instant needs a live call)", e.fake.RateCalls())
		}
		if len(classes(r2.Rates, shipping.ClassInstant)) == 0 || len(classes(r2.Rates, shipping.ClassRegular)) == 0 {
			t.Fatalf("want both classes, got %+v", r2.Rates)
		}
		if len(classes(r2.Rates, shipping.ClassRegular)) != len(r1.Rates) {
			t.Fatalf("regular rates duplicated or lost: %d vs %d", len(classes(r2.Rates, shipping.ClassRegular)), len(r1.Rates))
		}
	})

	t.Run("instant live call fails but regular cached: regular returned, no manual confirmation", func(t *testing.T) {
		sp := &stubProvider{rates: []shipping.Rate{{Courier: "JNE", Service: "REG", Class: shipping.ClassRegular, CostIDR: 18000}}}
		e := newEnv(t, nil, func(c *shipping.Config) { c.Provider = sp })
		if _, err := e.svc.Rates(ctx, in(destBDG, 1000, nil)); err != nil {
			t.Fatal(err)
		}
		sp.set(errors.New("down"), nil)
		r, err := e.svc.Rates(ctx, in(destBDG, 1000, nearCoord))
		if err != nil || r.NeedManualConfirmation || len(r.Rates) != 1 || r.Rates[0].IsFallback {
			t.Fatalf("got %+v, %v", r, err)
		}
	})
}

func TestInstantRequiresCoord_SHP10(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t, nil, nil)

	r, err := e.svc.Rates(ctx, in("FAKE-JKT-TEBET", 1000, nil))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(classes(r.Rates, shipping.ClassInstant)); n != 0 {
		t.Fatalf("instant rates without coordinate: %d", n)
	}
	if len(classes(r.Rates, shipping.ClassRegular)) == 0 {
		t.Fatal("regular rates missing")
	}

	r, err = e.svc.Rates(ctx, in("FAKE-JKT-TEBET", 1000, nearCoord))
	if err != nil || len(classes(r.Rates, shipping.ClassInstant)) == 0 {
		t.Fatalf("instant rates with coordinate expected: %+v %v", r, err)
	}

	t.Run("service drops instant rates a provider returns without coordinate", func(t *testing.T) {
		sp := &stubProvider{rates: []shipping.Rate{
			{Courier: "Gojek", Service: "Instant", Class: shipping.ClassInstant, CostIDR: 15000},
			{Courier: "JNE", Service: "REG", Class: shipping.ClassRegular, CostIDR: 18000},
		}}
		e := newEnv(t, nil, func(c *shipping.Config) { c.Provider = sp })
		r, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if len(r.Rates) != 1 || r.Rates[0].Class != shipping.ClassRegular {
			t.Fatalf("got %+v", r.Rates)
		}
	})
}

func TestTimeoutFallback_SHP06(t *testing.T) {
	ctx := context.Background()

	t.Run("slow provider honouring ctx -> flat fallback within timeout+margin", func(t *testing.T) {
		e := newEnv(t, []shipping.FakeOption{shipping.FakeWithDelay(3 * time.Second)}, nil)
		start := time.Now()
		r, err := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		el := time.Since(start)
		if err != nil {
			t.Fatal(err)
		}
		if el > 100*time.Millisecond+margin {
			t.Fatalf("took %v, want <= timeout+margin", el)
		}
		if el < 90*time.Millisecond {
			t.Fatalf("returned after %v, before the timeout; fallback must wait for timeout", el)
		}
		if len(r.Rates) != 1 || !r.Rates[0].IsFallback || r.Rates[0].CostIDR != flatCost || r.NeedManualConfirmation {
			t.Fatalf("got %+v", r)
		}
	})

	t.Run("provider ignoring ctx still returns within timeout+margin", func(t *testing.T) {
		sp := &stubProvider{delay: 2 * time.Second, ignoreCtx: true}
		e := newEnv(t, nil, func(c *shipping.Config) { c.Provider = sp })
		start := time.Now()
		r, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if el := time.Since(start); el > 100*time.Millisecond+margin {
			t.Fatalf("took %v", el)
		}
		if len(r.Rates) != 1 || !r.Rates[0].IsFallback {
			t.Fatalf("got %+v", r)
		}
	})

	t.Run("hanging provider", func(t *testing.T) {
		e := newEnv(t, []shipping.FakeOption{shipping.FakeWithHang()}, nil)
		start := time.Now()
		r, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if el := time.Since(start); el > 100*time.Millisecond+margin {
			t.Fatalf("took %v", el)
		}
		if !r.Rates[0].IsFallback {
			t.Fatalf("got %+v", r)
		}
	})

	t.Run("fast provider is not delayed or marked fallback", func(t *testing.T) {
		e := newEnv(t, []shipping.FakeOption{shipping.FakeWithDelay(10 * time.Millisecond)}, nil)
		r, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		for _, x := range r.Rates {
			if x.IsFallback {
				t.Fatalf("unexpected fallback: %+v", x)
			}
		}
		if len(r.Rates) == 0 {
			t.Fatal("no rates")
		}
	})

	t.Run("default timeout is 5 seconds", func(t *testing.T) {
		e := newEnv(t, []shipping.FakeOption{shipping.FakeWithDelay(5200 * time.Millisecond)}, func(c *shipping.Config) { c.Timeout = 0 })
		start := time.Now()
		r, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		el := time.Since(start)
		if el < 4900*time.Millisecond || el > 5*time.Second+margin {
			t.Fatalf("took %v, want about 5s", el)
		}
		if !r.Rates[0].IsFallback {
			t.Fatalf("got %+v", r)
		}
	})

	t.Run("caller cancellation also returns promptly", func(t *testing.T) {
		e := newEnv(t, []shipping.FakeOption{shipping.FakeWithHang()}, func(c *shipping.Config) { c.Timeout = 5 * time.Second })
		cctx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		defer cancel()
		start := time.Now()
		e.svc.Rates(cctx, in(destBDG, 1000, nil))
		if el := time.Since(start); el > 50*time.Millisecond+margin {
			t.Fatalf("took %v", el)
		}
	})
}

func TestProviderErrorFallback_SHP06(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("upstream 500 apikey=SECRET-KEY-123")

	t.Run("error -> flat fallback", func(t *testing.T) {
		e := newEnv(t, []shipping.FakeOption{shipping.FakeWithError(boom)}, nil)
		r, err := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if err != nil {
			t.Fatalf("service must not fail checkout: %v", err)
		}
		if len(r.Rates) != 1 || !r.Rates[0].IsFallback || r.Rates[0].Class != shipping.ClassRegular || r.Rates[0].CostIDR != flatCost || r.NeedManualConfirmation {
			t.Fatalf("got %+v", r)
		}
	})

	t.Run("error + zero flat rate -> manual confirmation", func(t *testing.T) {
		e := newEnv(t, []shipping.FakeOption{shipping.FakeWithError(boom)}, func(c *shipping.Config) { c.Fallback = shipping.NewFlatRateProvider(0) })
		r, err := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if err != nil || !r.NeedManualConfirmation || len(r.Rates) != 0 {
			t.Fatalf("got %+v, %v", r, err)
		}
	})

	t.Run("error + no fallback configured -> manual confirmation", func(t *testing.T) {
		e := newEnv(t, []shipping.FakeOption{shipping.FakeWithError(boom)}, func(c *shipping.Config) { c.Fallback = nil })
		r, err := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if err != nil || !r.NeedManualConfirmation || len(r.Rates) != 0 {
			t.Fatalf("got %+v, %v", r, err)
		}
	})

	t.Run("healthy provider never needs manual confirmation", func(t *testing.T) {
		e := newEnv(t, nil, nil)
		r, _ := e.svc.Rates(ctx, in(destBDG, 1000, nil))
		if r.NeedManualConfirmation || len(r.Rates) == 0 {
			t.Fatalf("got %+v", r)
		}
	})

	t.Run("invalid input is an error, not a fallback", func(t *testing.T) {
		e := newEnv(t, nil, nil)
		for _, ri := range []shipping.RateInput{
			{OriginAreaID: "", DestAreaID: destBDG, WeightG: 1000},
			{OriginAreaID: originID, DestAreaID: "", WeightG: 1000},
			{OriginAreaID: originID, DestAreaID: destBDG, WeightG: 0},
			{OriginAreaID: originID, DestAreaID: destBDG, WeightG: -5},
		} {
			if _, err := e.svc.Rates(ctx, ri); !errors.Is(err, shipping.ErrInvalidInput) {
				t.Errorf("%+v: err = %v, want ErrInvalidInput", ri, err)
			}
		}
		if e.fake.RateCalls() != 0 {
			t.Fatal("provider must not be called for invalid input")
		}
	})
}

func TestAPIKeyNeverLeaks_SHP02(t *testing.T) {
	boom := errors.New("upstream 401 apikey=SECRET-KEY-123")
	sp := &stubProvider{err: boom}
	e := newEnv(t, nil, func(c *shipping.Config) { c.Provider = sp })
	_, err := e.svc.SearchAreas(context.Background(), "bandung")
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("provider error text leaked: %v", err)
	}
	if !errors.Is(err, shipping.ErrProviderUnavailable) {
		t.Fatalf("err = %v, want ErrProviderUnavailable", err)
	}

	_, err = shipping.NewBiteshipProvider(shipping.BiteshipConfig{APIKey: "SECRET-KEY-123"})
	if !errors.Is(err, shipping.ErrLiveNotEnabled) || err.Error() != "live mode not enabled" || strings.Contains(err.Error(), "SECRET") {
		t.Fatalf("Biteship constructor err = %v", err)
	}
}

func TestSearchAreasService_SHP02(t *testing.T) {
	e := newEnv(t, nil, nil)
	got, err := e.svc.SearchAreas(context.Background(), "coblong")
	if err != nil || len(got) != 1 || got[0].ID != destBDG {
		t.Fatalf("got %+v, %v", got, err)
	}
	slow := newEnv(t, []shipping.FakeOption{shipping.FakeWithHang()}, nil)
	start := time.Now()
	if _, err := slow.svc.SearchAreas(context.Background(), "x"); !errors.Is(err, shipping.ErrProviderUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if el := time.Since(start); el > 100*time.Millisecond+margin {
		t.Fatalf("took %v", el)
	}
}

func TestInstantRounding_SHP14(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		in, step, want int64
	}{
		{10500, 1000, 11000}, {11000, 1000, 11000}, {11001, 1000, 12000}, {10999, 1000, 11000},
		{1, 1000, 1000}, {10500, 500, 10500}, {10501, 500, 11000}, {10500, 0, 10500}, {10500, 1, 10500},
		{0, 1000, 0},
	}
	for _, c := range cases {
		if got := shipping.RoundUpToMultiple(c.in, c.step); got != c.want {
			t.Errorf("RoundUpToMultiple(%d,%d) = %d, want %d", c.in, c.step, got, c.want)
		}
	}

	sp := &stubProvider{rates: []shipping.Rate{
		{Courier: "Gojek", Service: "Instant", Class: shipping.ClassInstant, CostIDR: 10500},
		{Courier: "Grab", Service: "Instant", Class: shipping.ClassInstant, CostIDR: 11001},
		{Courier: "JNE", Service: "REG", Class: shipping.ClassRegular, CostIDR: 10500},
	}}
	e := newEnv(t, nil, func(c *shipping.Config) { c.Provider = sp })
	r, err := e.svc.Rates(ctx, in(destBDG, 1000, nearCoord))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int64{}
	for _, x := range r.Rates {
		got[x.Courier] = x.CostIDR
	}
	if got["Gojek"] != 11000 || got["Grab"] != 12000 {
		t.Fatalf("instant not rounded up: %v", got)
	}
	if got["JNE"] != 10500 {
		t.Fatalf("regular must not be rounded: %v", got)
	}
}

func TestFlatRateProvider_SHP06(t *testing.T) {
	r, err := shipping.NewFlatRateProvider(25000).GetRates(context.Background(), in(destBDG, 1000, nearCoord))
	if err != nil || len(r) != 1 || r[0].CostIDR != 25000 || !r[0].IsFallback || r[0].Class != shipping.ClassRegular {
		t.Fatalf("got %+v, %v", r, err)
	}
	r, err = shipping.NewFlatRateProvider(0).GetRates(context.Background(), in(destBDG, 1000, nil))
	if err != nil || len(r) != 0 {
		t.Fatalf("zero flat rate must yield no rates, got %+v, %v", r, err)
	}
}
