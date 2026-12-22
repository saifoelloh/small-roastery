package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/db"
	"smallroastery/internal/auth"
	"smallroastery/internal/captcha"
	"smallroastery/internal/catalog"
	"smallroastery/internal/checkout"
	"smallroastery/internal/clock"
	"smallroastery/internal/discount"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/inventory"
	"smallroastery/internal/media"
	"smallroastery/internal/notify"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
)

const usage = "usage: server api | worker | migrate | admin-create --email <email> | admin-reset-password --email <email>"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1], os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, cmd string, args []string) error {
	switch cmd {
	case "api":
		return runAPI(ctx)
	case "worker":
		return runWorker(ctx)
	case "migrate", "admin-create", "admin-reset-password":
		pool, err := openPool(ctx)
		if err != nil {
			return err
		}
		defer pool.Close()
		switch cmd {
		case "migrate":
			if err := db.Migrate(ctx, pool); err != nil {
				return err
			}
			fmt.Println("migrations applied")
			return nil
		case "admin-create":
			return adminCreate(ctx, auth.NewService(pool, clock.System{}), args, os.Stdout, os.Stderr)
		default:
			return adminResetPassword(ctx, auth.NewService(pool, clock.System{}), args, os.Stdout, os.Stderr)
		}
	default:
		return fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
}

func openPool(ctx context.Context) (*pgxpool.Pool, error) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}
	return pgxpool.New(ctx, url)
}

func runAPI(ctx context.Context) error {
	pool, err := openPool(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	settingsSvc := settings.NewService(pool, clock.System{})
	invSvc := inventory.New(pool, clock.System{}, inventoryConfig(settingsSvc))
	var stock catalog.Availability = invSvc
	if os.Getenv("DEMO_STOCK") == "true" {
		stock = catalog.NewDemoStock(clock.System{})
		slog.Warn("DEMO_STOCK is on: product availability is simulated")
	}
	mode, err := providerMode()
	if err != nil {
		return err
	}
	provider, err := shippingProvider(mode)
	if err != nil {
		return err
	}
	verifier, err := captcha.New(mode)
	if err != nil {
		return err
	}
	mailer, alerter, err := notify.NewProviders(mode)
	if err != nil {
		return err
	}
	outbox := notify.NewPostgresOutbox(pool)
	notifier := notify.NewNotifier(mailer, alerter, outbox, os.Getenv("ADMIN_EMAIL"))
	rateCache := shipping.NewPostgresRateCache(pool, clock.System{})
	discountSvc := discount.NewService(pool, clock.System{})
	checkoutSvc, err := checkout.New(checkout.Deps{
		Pool: pool, Clock: clock.System{}, Settings: settingsSvc, Inventory: invSvc, Discount: discountSvc,
		Orders: orders.NewService(clock.System{}), Provider: provider, RateCache: rateCache, Captcha: verifier, Notifier: notifier,
		PublicBaseURL: os.Getenv("PUBLIC_BASE_URL"),
	})
	if err != nil {
		return err
	}
	flowSvc, err := orderflow.New(orderflow.Deps{
		Pool: pool, Clock: clock.System{}, Settings: settingsSvc, Inventory: invSvc, Discount: discountSvc,
		Orders: orders.NewService(clock.System{}), Notifier: notifier, PublicBaseURL: os.Getenv("PUBLIC_BASE_URL"),
	})
	if err != nil {
		return err
	}
	limits, err := orderLimits()
	if err != nil {
		return err
	}
	handler := httpserver.New(httpserver.Deps{
		Auth:             auth.NewService(pool, clock.System{}),
		Media:            media.NewStore(uploadDir()),
		Catalog:          catalog.NewService(pool, clock.System{}, stock),
		Inventory:        invSvc,
		Discount:         discountSvc,
		Settings:         settingsSvc,
		ShippingProvider: provider,
		RateCache:        rateCache,
		Checkout:         checkoutSvc,
		Flow:             flowSvc,
		DailyCapFull:     checkoutSvc.DailyCapFull,
		Captcha:          verifier,
		Notifier:         notifier,
		OrderLimits:      httpserver.NewOrderLimits(clock.System{}, limits),
		ProviderMode:     mode,
		DevRoutes:        devRoutesEnabled(),
		OutboxList:       outbox.List,
		CookieSecure:     os.Getenv("COOKIE_SECURE") != "false", // set COOKIE_SECURE=false only for plain-http local development
		TrustProxy:       os.Getenv("TRUST_PROXY") == "true",
	})
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("api listening", "addr", addr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

// inventoryConfig feeds inventory the shrink and rest-day settings owned by the settings module.
func inventoryConfig(s *settings.Service) inventory.Config {
	return inventory.Config{
		ShrinkBP: func(ctx context.Context, productType string) (int, error) {
			snap, err := s.Get(ctx)
			if err != nil {
				return 0, fmt.Errorf("load shrink setting: %w", err)
			}
			pct := snap.ShrinkDefaultPct.Filter
			if productType == "ESPRESSO" {
				pct = snap.ShrinkDefaultPct.Espresso
			}
			return int(math.Round(pct * 100)), nil
		},
		RestDays: func(ctx context.Context) (int, error) {
			snap, err := s.Get(ctx)
			if err != nil {
				return 0, fmt.Errorf("load rest days setting: %w", err)
			}
			return snap.RestDays, nil
		},
	}
}

func uploadDir() string {
	if d := os.Getenv("UPLOAD_DIR"); d != "" {
		return d
	}
	return "./uploads"
}
