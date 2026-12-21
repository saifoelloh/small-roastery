package shipping

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"
)

const defaultTimeout = 5 * time.Second // SHP-06

// Config wires a Service. Fallback may be nil (then manual confirmation).
// Cache may be nil or CacheTTL <= 0 to disable caching.
type Config struct {
	Provider        Provider
	Fallback        Provider
	Cache           RateCache
	Timeout         time.Duration
	CacheTTL        time.Duration
	InstantRounding int64
}

// Result is what checkout shows. NeedManualConfirmation means no usable rate exists.
type Result struct {
	Rates                  []Rate
	NeedManualConfirmation bool
	CacheHit               bool
}

type Service struct{ cfg Config }

func NewService(cfg Config) (*Service, error) {
	if cfg.Provider == nil {
		return nil, fmt.Errorf("new shipping service: %w", ErrInvalidInput)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	return &Service{cfg: cfg}, nil
}

func withTimeout[T any](ctx context.Context, d time.Duration, fn func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	type res struct {
		v   T
		err error
	}
	ch := make(chan res, 1)
	go func() {
		v, err := fn(ctx)
		ch <- res{v, err}
	}()
	select {
	case r := <-ch:
		return r.v, r.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

func (s *Service) SearchAreas(ctx context.Context, query string) ([]Area, error) {
	areas, err := withTimeout(ctx, s.cfg.Timeout, func(c context.Context) ([]Area, error) {
		return s.cfg.Provider.SearchAreas(c, query)
	})
	if err != nil {
		slog.WarnContext(ctx, "shipping area search failed", "err", err)
		return nil, fmt.Errorf("search areas: %w", ErrProviderUnavailable)
	}
	return areas, nil
}

func (s *Service) caching() bool { return s.cfg.Cache != nil && s.cfg.CacheTTL > 0 }

// Rates returns regular rates (cached) plus instant rates (live, only with a
// destination coordinate). Provider failure falls back to the flat rate.
func (s *Service) Rates(ctx context.Context, in RateInput) (Result, error) {
	if in.OriginAreaID == "" || in.DestAreaID == "" || in.WeightG <= 0 {
		return Result{}, fmt.Errorf("rates: %w", ErrInvalidInput)
	}
	wantInstant := in.DestCoord != nil
	key := CacheKey(in)

	var cached []Rate
	hit := false
	if s.caching() {
		if c, ok, err := s.cfg.Cache.Get(ctx, key); err == nil && ok {
			cached, hit = c, true
		}
	}
	if hit && !wantInstant {
		return Result{Rates: sortRates(cached), CacheHit: true}, nil
	}

	live, err := withTimeout(ctx, s.cfg.Timeout, func(c context.Context) ([]Rate, error) {
		return s.cfg.Provider.GetRates(c, in)
	})
	if err != nil {
		slog.WarnContext(ctx, "shipping provider failed", "err", err)
		if hit {
			return Result{Rates: sortRates(cached), CacheHit: true}, nil
		}
		return s.fallback(ctx, in), nil
	}

	var regular, instant []Rate
	for _, r := range live {
		switch {
		case r.Class == ClassInstant && wantInstant:
			r.CostIDR = RoundUpToMultiple(r.CostIDR, s.cfg.InstantRounding)
			instant = append(instant, r)
		case r.Class == ClassRegular:
			regular = append(regular, r)
		}
	}
	if hit {
		regular = cached
	} else if len(regular) > 0 && s.caching() {
		_ = s.cfg.Cache.Set(ctx, key, regular, s.cfg.CacheTTL) // best effort
	}
	if len(regular) == 0 && len(instant) == 0 {
		return s.fallback(ctx, in), nil
	}
	return Result{Rates: sortRates(slices.Concat(regular, instant)), CacheHit: hit}, nil
}

func (s *Service) fallback(ctx context.Context, in RateInput) Result {
	if s.cfg.Fallback != nil {
		if rs, err := s.cfg.Fallback.GetRates(ctx, in); err == nil && len(rs) > 0 {
			out := make([]Rate, 0, len(rs))
			for _, r := range rs {
				if r.Class == ClassRegular {
					r.IsFallback = true
					out = append(out, r)
				}
			}
			if len(out) > 0 {
				return Result{Rates: out}
			}
		}
	}
	return Result{NeedManualConfirmation: true}
}

func sortRates(rs []Rate) []Rate {
	out := slices.Clone(rs)
	slices.SortStableFunc(out, func(a, b Rate) int {
		if a.Class != b.Class {
			if a.Class == ClassRegular {
				return -1
			}
			return 1
		}
		switch {
		case a.CostIDR < b.CostIDR:
			return -1
		case a.CostIDR > b.CostIDR:
			return 1
		}
		return 0
	})
	return out
}
