// Package scheduler runs the periodic order jobs in one worker process (TRD section 6, ORD-03).
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
)

// lockKey is the advisory lock that keeps a single worker alive across all instances.
const lockKey int64 = 0x5352574f524b4552 // "SRWORKER"

// ErrAlreadyRunning means another worker holds the advisory lock.
var ErrAlreadyRunning = errors.New("scheduler: another worker is running")

// Job is one periodic task. Its error is logged and never stops the loop.
type Job struct {
	Name  string
	Every time.Duration
	Run   func(ctx context.Context) error
}

type Config struct {
	Pool  *pgxpool.Pool
	Clock clock.Clock
	Jobs  []Job
	// Sleep waits for d or until ctx ends; nil means a real timer. Tests advance a fake clock here.
	Sleep func(ctx context.Context, d time.Duration) error
}

type Worker struct{ c Config }

func New(c Config) *Worker {
	if c.Sleep == nil {
		c.Sleep = realSleep
	}
	return &Worker{c: c}
}

func realSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Run takes the advisory lock, then runs the jobs until ctx ends. It returns ErrAlreadyRunning without running
// anything when the lock is taken. A job is due when its interval has passed on the clock since it last started.
func (w *Worker) Run(ctx context.Context) error {
	if len(w.c.Jobs) == 0 {
		return errors.New("scheduler: no jobs")
	}
	conn, err := w.c.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("scheduler: acquire connection: %w", err)
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, lockKey).Scan(&locked); err != nil {
		return fmt.Errorf("scheduler: take advisory lock: %w", err)
	}
	if !locked {
		return ErrAlreadyRunning
	}
	defer func() {
		// Closing the session drops the lock too, so a failed unlock must not leave the connection in the pool.
		uctx := context.WithoutCancel(ctx)
		var ok bool
		if err := conn.QueryRow(uctx, `SELECT pg_advisory_unlock($1)`, lockKey).Scan(&ok); err != nil || !ok {
			_ = conn.Hijack().Close(uctx)
		}
	}()

	shortest := w.c.Jobs[0].Every
	for _, j := range w.c.Jobs {
		shortest = min(shortest, j.Every)
	}
	last := make(map[string]time.Time, len(w.c.Jobs))
	for {
		now := w.c.Clock.Now()
		for _, j := range w.c.Jobs {
			if prev, ran := last[j.Name]; ran && now.Sub(prev) < j.Every {
				continue
			}
			last[j.Name] = now
			if err := j.Run(ctx); err != nil && ctx.Err() == nil {
				slog.ErrorContext(ctx, "worker job failed", "job", j.Name, "err", err)
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		if err := w.c.Sleep(ctx, shortest); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("scheduler: sleep: %w", err)
		}
		if ctx.Err() != nil {
			return nil
		}
	}
}
