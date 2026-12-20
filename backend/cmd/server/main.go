package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/db"
	"smallroastery/internal/auth"
	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/media"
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
		return errors.New("worker not implemented yet")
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
	var stock catalog.Availability = catalog.NoStock{} // inventory replaces this in BE-21
	if os.Getenv("DEMO_STOCK") == "true" {
		stock = catalog.NewDemoStock(clock.System{})
		slog.Warn("DEMO_STOCK is on: product availability is simulated")
	}
	handler := httpserver.New(httpserver.Deps{
		Auth:         auth.NewService(pool, clock.System{}),
		Media:        media.NewStore(uploadDir()),
		Catalog:      catalog.NewService(pool, clock.System{}, stock),
		CookieSecure: os.Getenv("COOKIE_SECURE") != "false", // set COOKIE_SECURE=false only for plain-http local development
		TrustProxy:   os.Getenv("TRUST_PROXY") == "true",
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

func uploadDir() string {
	if d := os.Getenv("UPLOAD_DIR"); d != "" {
		return d
	}
	return "./uploads"
}
