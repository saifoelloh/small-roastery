package ratelimit_test

import (
	"testing"
	"time"

	"smallroastery/internal/clock"
	"smallroastery/internal/ratelimit"
)

func TestLimiter(t *testing.T) {
	start := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)

	t.Run("allows up to the limit within the window, then blocks", func(t *testing.T) {
		clk := clock.NewFake(start)
		l := ratelimit.New(clk, 3, time.Minute)
		for i := range 3 {
			if !l.Allow("ip") {
				t.Fatalf("attempt %d blocked, want allowed", i+1)
			}
		}
		if l.Allow("ip") {
			t.Fatal("4th attempt allowed, want blocked")
		}
	})

	t.Run("keys are independent", func(t *testing.T) {
		l := ratelimit.New(clock.NewFake(start), 1, time.Minute)
		if !l.Allow("a") || !l.Allow("b") {
			t.Fatal("independent keys must not share a budget")
		}
	})

	t.Run("attempts expire after the window", func(t *testing.T) {
		clk := clock.NewFake(start)
		l := ratelimit.New(clk, 1, time.Minute)
		if !l.Allow("k") {
			t.Fatal("first attempt blocked")
		}
		clk.Advance(59 * time.Second)
		if l.Allow("k") {
			t.Fatal("allowed 1s before the window ends")
		}
		clk.Advance(2 * time.Second)
		if !l.Allow("k") {
			t.Fatal("still blocked after the window ended")
		}
	})

	t.Run("blocked attempts do not extend the block", func(t *testing.T) {
		clk := clock.NewFake(start)
		l := ratelimit.New(clk, 1, time.Minute)
		l.Allow("k")
		for range 10 {
			clk.Advance(5 * time.Second)
			l.Allow("k")
		}
		clk.Advance(11 * time.Second)
		if !l.Allow("k") {
			t.Fatal("rejected attempts must not be counted")
		}
	})
}
