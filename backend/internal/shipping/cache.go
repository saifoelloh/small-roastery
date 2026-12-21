package shipping

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"smallroastery/internal/clock"
)

// RateCache stores regular rates. A Postgres implementation can replace MemoryCache.
type RateCache interface {
	Get(ctx context.Context, key string) ([]Rate, bool, error)
	Set(ctx context.Context, key string, rates []Rate, ttl time.Duration) error
}

// CacheKey identifies (origin, destination, weight) per SHP-05.
func CacheKey(in RateInput) string {
	return fmt.Sprintf("%s|%s|%d", in.OriginAreaID, in.DestAreaID, in.WeightG)
}

type cacheEntry struct {
	rates   []Rate
	expires time.Time
}

// MemoryCache is an in-process RateCache with TTL driven by an injected clock.
type MemoryCache struct {
	clk clock.Clock
	mu  sync.Mutex
	m   map[string]cacheEntry
}

func NewMemoryCache(clk clock.Clock) *MemoryCache {
	return &MemoryCache{clk: clk, m: map[string]cacheEntry{}}
}

func (c *MemoryCache) Get(_ context.Context, key string) ([]Rate, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[key]
	if !ok {
		return nil, false, nil
	}
	if !c.clk.Now().Before(e.expires) {
		delete(c.m, key)
		return nil, false, nil
	}
	return slices.Clone(e.rates), true, nil
}

func (c *MemoryCache) Set(_ context.Context, key string, rates []Rate, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[key] = cacheEntry{rates: slices.Clone(rates), expires: c.clk.Now().Add(ttl)}
	return nil
}
