package scheduler_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"smallroastery/internal/clock"
	"smallroastery/internal/scheduler"
	"smallroastery/internal/testutil"
)

var t0 = time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)

// ticker returns a Sleep that advances clk by the requested duration and cancels ctx after n sleeps.
func ticker(clk *clock.Fake, n int, cancel context.CancelFunc) (func(context.Context, time.Duration) error, *atomic.Int64) {
	var sleeps atomic.Int64
	return func(ctx context.Context, d time.Duration) error {
		if int(sleeps.Add(1)) > n {
			cancel()
			return ctx.Err()
		}
		clk.Advance(d)
		return nil
	}, &sleeps
}

func TestWorkerSchedule(t *testing.T) {
	pool := testutil.NewDB(t)
	clk := clock.NewFake(t0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var expiry, alerts atomic.Int64
	sleep, sleeps := ticker(clk, 12, cancel)
	w := scheduler.New(scheduler.Config{
		Pool: pool, Clock: clk, Sleep: sleep,
		Jobs: []scheduler.Job{
			{Name: "expire", Every: 5 * time.Minute, Run: func(context.Context) error { expiry.Add(1); return nil }},
			{Name: "claim-alert", Every: time.Minute, Run: func(context.Context) error { alerts.Add(1); return nil }},
		},
	})
	if err := w.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := sleeps.Load(); got < 12 {
		t.Fatalf("sleeps = %d, want at least 12", got)
	}
	if got := expiry.Load(); got != 3 {
		t.Errorf("[ORD-03] expiry ran %d times in 12 minutes, want 3 (minutes 0, 5, 10)", got)
	}
	if got := alerts.Load(); got != 13 {
		t.Errorf("[NTF-09] claim alert ran %d times in 12 minutes, want 13 (every minute from 0 to 12)", got)
	}
}

func TestWorkerSleepsAtTheShortestInterval(t *testing.T) {
	pool := testutil.NewDB(t)
	clk := clock.NewFake(t0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var asked []time.Duration
	w := scheduler.New(scheduler.Config{
		Pool: pool, Clock: clk,
		Sleep: func(ctx context.Context, d time.Duration) error {
			asked = append(asked, d)
			clk.Advance(d)
			if len(asked) == 2 {
				cancel()
			}
			return nil
		},
		Jobs: []scheduler.Job{{Name: "expire", Every: 5 * time.Minute, Run: func(context.Context) error { return nil }}},
	})
	if err := w.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(asked) < 1 || asked[0] != 5*time.Minute {
		t.Errorf("[ORD-03] sleeps = %v, want 5m0s", asked)
	}
}

func TestWorkerJobErrorDoesNotStopLoop(t *testing.T) {
	pool := testutil.NewDB(t)
	clk := clock.NewFake(t0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var runs atomic.Int64
	sleep, _ := ticker(clk, 3, cancel)
	w := scheduler.New(scheduler.Config{
		Pool: pool, Clock: clk, Sleep: sleep,
		Jobs: []scheduler.Job{{Name: "boom", Every: time.Minute, Run: func(context.Context) error { runs.Add(1); return errors.New("db down") }}},
	})
	if err := w.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := runs.Load(); got != 4 {
		t.Errorf("[ORD-03] failing job ran %d times, want 4 (the loop survives errors)", got)
	}
}

func TestWorkerSingleInstance(t *testing.T) {
	pool := testutil.NewDB(t)
	clk := clock.NewFake(t0)

	var aRuns, bRuns atomic.Int64
	inLoop := make(chan struct{})
	release := make(chan struct{})
	ctxA, cancelA := context.WithCancel(context.Background())
	defer cancelA()
	a := scheduler.New(scheduler.Config{
		Pool: pool, Clock: clk,
		Sleep: func(ctx context.Context, _ time.Duration) error {
			select {
			case inLoop <- struct{}{}:
			default:
			}
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		},
		Jobs: []scheduler.Job{{Name: "expire", Every: 5 * time.Minute, Run: func(context.Context) error { aRuns.Add(1); return nil }}},
	})
	doneA := make(chan error, 1)
	go func() { doneA <- a.Run(ctxA) }()
	select {
	case <-inLoop:
	case <-time.After(10 * time.Second):
		t.Fatal("worker A never reached its loop")
	}

	b := scheduler.New(scheduler.Config{Pool: pool, Clock: clk, Jobs: []scheduler.Job{
		{Name: "expire", Every: 5 * time.Minute, Run: func(context.Context) error { bRuns.Add(1); return nil }},
	}})
	ctxB, cancelB := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelB()
	if err := b.Run(ctxB); !errors.Is(err, scheduler.ErrAlreadyRunning) {
		t.Fatalf("[ORD-03] second worker error = %v, want ErrAlreadyRunning", err)
	}
	if bRuns.Load() != 0 {
		t.Errorf("[ORD-03] second worker ran its job %d times, want 0", bRuns.Load())
	}
	if aRuns.Load() != 1 {
		t.Errorf("[ORD-03] first worker ran %d times, want 1", aRuns.Load())
	}

	cancelA()
	if err := <-doneA; err != nil {
		t.Fatalf("worker A stop: %v", err)
	}
	// The lock is gone with the first worker, so a new one takes over.
	ctxC, cancelC := context.WithCancel(context.Background())
	defer cancelC()
	var cRuns atomic.Int64
	sleepC, _ := ticker(clk, 0, cancelC)
	c := scheduler.New(scheduler.Config{Pool: pool, Clock: clk, Sleep: sleepC, Jobs: []scheduler.Job{
		{Name: "expire", Every: 5 * time.Minute, Run: func(context.Context) error { cRuns.Add(1); return nil }},
	}})
	if err := c.Run(ctxC); err != nil {
		t.Fatalf("[ORD-03] takeover error = %v", err)
	}
	if cRuns.Load() != 1 {
		t.Errorf("[ORD-03] takeover worker ran %d times, want 1", cRuns.Load())
	}
}
