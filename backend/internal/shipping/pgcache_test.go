package shipping_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"smallroastery/internal/clock"
	"smallroastery/internal/shipping"
	"smallroastery/internal/testutil"
)

func TestRateCacheContract_SHP05(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	rates := []shipping.Rate{
		{Courier: "jne", Service: "reg", Class: shipping.ClassRegular, CostIDR: 18000, ETDText: "2-3 hari"},
		{Courier: "sicepat", Service: "halu", Class: shipping.ClassRegular, CostIDR: 12000, ETDText: "1-2 hari", IsFallback: true},
	}
	impls := map[string]func(*clock.Fake) shipping.RateCache{
		"memory": func(c *clock.Fake) shipping.RateCache { return shipping.NewMemoryCache(c) },
		"postgres": func(c *clock.Fake) shipping.RateCache {
			return shipping.NewPostgresRateCache(testutil.NewMigratedDB(t), c)
		},
	}
	for name, mk := range impls {
		t.Run(name, func(t *testing.T) {
			t.Run("miss on empty cache", func(t *testing.T) {
				c := mk(clock.NewFake(start))
				if _, ok, err := c.Get(ctx, "a|b|1000"); ok || err != nil {
					t.Fatalf("ok=%v err=%v", ok, err)
				}
			})
			t.Run("hit within TTL returns the same rates, miss at expiry", func(t *testing.T) {
				clk := clock.NewFake(start)
				c := mk(clk)
				if err := c.Set(ctx, "k", rates, 10*time.Minute); err != nil {
					t.Fatal(err)
				}
				clk.Advance(10*time.Minute - time.Second)
				got, ok, err := c.Get(ctx, "k")
				if err != nil || !ok || len(got) != 2 || got[0] != rates[0] || got[1] != rates[1] {
					t.Fatalf("got %+v ok=%v err=%v", got, ok, err)
				}
				clk.Advance(time.Second)
				if _, ok, _ := c.Get(ctx, "k"); ok {
					t.Fatal("entry returned at its expiry instant")
				}
				clk.Advance(time.Hour)
				if _, ok, _ := c.Get(ctx, "k"); ok {
					t.Fatal("expired entry returned")
				}
			})
			t.Run("zero TTL is never returned", func(t *testing.T) {
				c := mk(clock.NewFake(start))
				_ = c.Set(ctx, "z", rates, 0)
				if _, ok, _ := c.Get(ctx, "z"); ok {
					t.Fatal("zero-TTL entry returned")
				}
			})
			t.Run("set overwrites value and TTL", func(t *testing.T) {
				clk := clock.NewFake(start)
				c := mk(clk)
				_ = c.Set(ctx, "k", rates, time.Minute)
				_ = c.Set(ctx, "k", rates[:1], time.Hour)
				clk.Advance(30 * time.Minute)
				got, ok, _ := c.Get(ctx, "k")
				if !ok || len(got) != 1 || got[0] != rates[0] {
					t.Fatalf("got %+v ok=%v", got, ok)
				}
			})
			t.Run("keys are independent", func(t *testing.T) {
				c := mk(clock.NewFake(start))
				k1 := shipping.CacheKey(shipping.RateInput{OriginAreaID: "A", DestAreaID: "B", WeightG: 1000})
				k2 := shipping.CacheKey(shipping.RateInput{OriginAreaID: "A", DestAreaID: "B", WeightG: 2000})
				_ = c.Set(ctx, k1, rates, time.Hour)
				if _, ok, _ := c.Get(ctx, k2); ok {
					t.Fatal("different weight hit the same entry")
				}
				if _, ok, _ := c.Get(ctx, k1); !ok {
					t.Fatal("own key missed")
				}
			})
			t.Run("large payload round-trips", func(t *testing.T) {
				c := mk(clock.NewFake(start))
				big := make([]shipping.Rate, 300)
				for i := range big {
					big[i] = shipping.Rate{Courier: "jne", Service: fmt.Sprintf("svc-%d", i), Class: shipping.ClassRegular, CostIDR: int64(1000 + i), ETDText: "2-3 hari"}
				}
				if err := c.Set(ctx, "big", big, time.Hour); err != nil {
					t.Fatal(err)
				}
				got, ok, err := c.Get(ctx, "big")
				if err != nil || !ok || len(got) != 300 || got[299] != big[299] {
					t.Fatalf("len=%d ok=%v err=%v", len(got), ok, err)
				}
			})
		})
	}
}

func TestPostgresRateCache_SHP05(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC))
	c := shipping.NewPostgresRateCache(pool, clk)
	r := []shipping.Rate{{Courier: "jne", CostIDR: 1}}

	t.Run("upsert keeps a single row per key", func(t *testing.T) {
		_ = c.Set(ctx, "k", r, time.Hour)
		_ = c.Set(ctx, "k", r, time.Hour)
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM shipping_rate_cache WHERE key='k'`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("rows=%d err=%v", n, err)
		}
	})
	t.Run("DeleteExpired removes only expired rows", func(t *testing.T) {
		_ = c.Set(ctx, "old", r, time.Minute)
		_ = c.Set(ctx, "new", r, 2*time.Hour)
		clk.Advance(time.Hour)
		n, err := c.DeleteExpired(ctx)
		if err != nil || n != 2 { // "k" (1h TTL, expires exactly now) and "old"
			t.Fatalf("deleted=%d err=%v", n, err)
		}
		if _, ok, _ := c.Get(ctx, "new"); !ok {
			t.Fatal("live row deleted")
		}
	})
	t.Run("over-long key is rejected by the database", func(t *testing.T) {
		long := make([]byte, 300)
		for i := range long {
			long[i] = 'a'
		}
		if err := c.Set(ctx, string(long), r, time.Hour); err == nil {
			t.Fatal("300-char key accepted")
		}
	})
	t.Run("payload must be a JSON array", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `INSERT INTO shipping_rate_cache (key, payload, expires_at) VALUES ('bad', '{"a":1}', now())`); err == nil {
			t.Fatal("object payload accepted")
		}
	})
}
