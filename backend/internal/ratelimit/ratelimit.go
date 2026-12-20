// Package ratelimit provides a small in-memory sliding-window limiter (single API instance).
package ratelimit

import (
	"sync"
	"time"

	"smallroastery/internal/clock"
)

// Limiter allows at most limit attempts per key within window. Rejected attempts are not recorded.
type Limiter struct {
	clk    clock.Clock
	limit  int
	window time.Duration

	mu   sync.Mutex
	hits map[string][]time.Time
}

func New(clk clock.Clock, limit int, window time.Duration) *Limiter {
	return &Limiter{clk: clk, limit: limit, window: window, hits: map[string][]time.Time{}}
}

// Allow records an attempt for key and reports whether it is within the limit.
func (l *Limiter) Allow(key string) bool {
	now := l.clk.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}
