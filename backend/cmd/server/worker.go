package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
	"smallroastery/internal/discount"
	"smallroastery/internal/inventory"
	"smallroastery/internal/notify"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orders"
	"smallroastery/internal/scheduler"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
)

// workerJobs are the periodic order jobs (TRD section 6) and the cleanup of expired rows.
func workerJobs(flow *orderflow.Service, pool *pgxpool.Pool) []scheduler.Job {
	return []scheduler.Job{
		{Name: "expire-orders", Every: 5 * time.Minute, Run: func(ctx context.Context) error {
			n, err := flow.ExpireDue(ctx)
			if n > 0 {
				slog.InfoContext(ctx, "orders expired", "count", n)
			}
			return err
		}},
		{Name: "claim-alert", Every: time.Minute, Run: func(ctx context.Context) error {
			n, err := flow.AlertClaims(ctx)
			if n > 0 {
				slog.InfoContext(ctx, "claim alerts sent", "count", n)
			}
			return err
		}},
		{Name: "auto-complete", Every: time.Hour, Run: func(ctx context.Context) error {
			n, err := flow.CompleteDue(ctx)
			if n > 0 {
				slog.InfoContext(ctx, "orders completed", "count", n)
			}
			return err
		}},
		{Name: "cleanup-expired", Every: time.Hour, Run: func(ctx context.Context) error {
			sessions, errSessions := dbgen.New(pool).DeleteExpiredSessions(ctx, clock.System{}.Now())
			if errSessions != nil {
				errSessions = fmt.Errorf("delete expired sessions: %w", errSessions)
			}
			rates, errRates := shipping.NewPostgresRateCache(pool, clock.System{}).DeleteExpired(ctx)
			if sessions+rates > 0 {
				slog.InfoContext(ctx, "expired rows deleted", "sessions", sessions, "rates", rates)
			}
			return errors.Join(errSessions, errRates)
		}},
	}
}

// runWorker is the single background process; the advisory lock keeps a second instance from running jobs.
func runWorker(ctx context.Context) error {
	pool, err := openPool(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()
	mode, err := providerMode()
	if err != nil {
		return err
	}
	mailer, alerter, err := notify.NewProviders(mode)
	if err != nil {
		return err
	}
	notifier := notify.NewNotifier(mailer, alerter, notify.NewPostgresOutbox(pool), os.Getenv("ADMIN_EMAIL"))
	settingsSvc := settings.NewService(pool, clock.System{})
	flow, err := orderflow.New(orderflow.Deps{
		Pool: pool, Clock: clock.System{}, Settings: settingsSvc,
		Inventory: inventory.New(pool, clock.System{}, inventoryConfig(settingsSvc)),
		Discount:  discount.NewService(pool, clock.System{}), Orders: orders.NewService(clock.System{}),
		Notifier: notifier, PublicBaseURL: os.Getenv("PUBLIC_BASE_URL"),
	})
	if err != nil {
		return err
	}
	slog.Info("worker started")
	err = scheduler.New(scheduler.Config{Pool: pool, Clock: clock.System{}, Jobs: workerJobs(flow, pool)}).Run(ctx)
	if err != nil {
		return fmt.Errorf("worker: %w", err)
	}
	return nil
}
