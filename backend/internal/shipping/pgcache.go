package shipping

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
)

// PostgresRateCache is a RateCache backed by shipping_rate_cache. Expiry is decided
// by the injected clock, not by the database clock.
type PostgresRateCache struct {
	q   *dbgen.Queries
	clk clock.Clock
}

func NewPostgresRateCache(pool *pgxpool.Pool, clk clock.Clock) *PostgresRateCache {
	return &PostgresRateCache{q: dbgen.New(pool), clk: clk}
}

func (c *PostgresRateCache) Get(ctx context.Context, key string) ([]Rate, bool, error) {
	raw, err := c.q.GetRateCache(ctx, dbgen.GetRateCacheParams{Key: key, ExpiresAt: c.clk.Now()})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("shipping: cache get: %w", err)
	}
	var rates []Rate
	if err := json.Unmarshal(raw, &rates); err != nil {
		return nil, false, fmt.Errorf("shipping: cache decode: %w", err)
	}
	return rates, true, nil
}

func (c *PostgresRateCache) Set(ctx context.Context, key string, rates []Rate, ttl time.Duration) error {
	if rates == nil {
		rates = []Rate{}
	}
	raw, err := json.Marshal(rates)
	if err != nil {
		return fmt.Errorf("shipping: cache encode: %w", err)
	}
	if err := c.q.UpsertRateCache(ctx, dbgen.UpsertRateCacheParams{Key: key, Payload: raw, ExpiresAt: c.clk.Now().Add(ttl)}); err != nil {
		return fmt.Errorf("shipping: cache set: %w", err)
	}
	return nil
}

// DeleteExpired removes rows whose TTL has passed and returns how many.
func (c *PostgresRateCache) DeleteExpired(ctx context.Context) (int64, error) {
	n, err := c.q.DeleteExpiredRateCache(ctx, c.clk.Now())
	if err != nil {
		return 0, fmt.Errorf("shipping: cache cleanup: %w", err)
	}
	return n, nil
}
