package clock_test

import (
	"sync"
	"testing"
	"time"

	"smallroastery/internal/clock"
)

func TestFake(t *testing.T) {
	start := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)

	t.Run("returns the start time until advanced", func(t *testing.T) {
		f := clock.NewFake(start)
		if got := f.Now(); !got.Equal(start) {
			t.Fatalf("Now() = %v, want %v", got, start)
		}
	})

	t.Run("Advance moves time forward and Set jumps", func(t *testing.T) {
		f := clock.NewFake(start)
		f.Advance(179 * time.Second)
		if got, want := f.Now(), start.Add(179*time.Second); !got.Equal(want) {
			t.Fatalf("after Advance: %v, want %v", got, want)
		}
		f.Set(start.Add(time.Hour))
		if got, want := f.Now(), start.Add(time.Hour); !got.Equal(want) {
			t.Fatalf("after Set: %v, want %v", got, want)
		}
	})

	t.Run("is safe for concurrent use", func(t *testing.T) {
		f := clock.NewFake(start)
		var wg sync.WaitGroup
		for range 100 {
			wg.Add(1)
			go func() { defer wg.Done(); f.Advance(time.Second); _ = f.Now() }()
		}
		wg.Wait()
		if got, want := f.Now(), start.Add(100*time.Second); !got.Equal(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	})
}

func TestSystem(t *testing.T) {
	before := time.Now()
	got := clock.System{}.Now()
	if got.Before(before) || time.Since(got) > time.Second {
		t.Fatalf("System.Now() = %v, not close to real time", got)
	}
}
