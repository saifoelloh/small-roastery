package db_test

import (
	"context"
	"testing"

	"smallroastery/db"
	"smallroastery/internal/testutil"
)

func TestSchema(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)

	exec := func(q string, args ...any) error {
		_, err := pool.Exec(ctx, q, args...)
		return err
	}
	insertProduct := func(slug, typ, series string) error {
		return exec(`INSERT INTO products (slug, name, type, series, is_active) VALUES ($1, 'x', $2, $3, false)`, slug, typ, series)
	}

	t.Run("[CAT-07] product type and series accept only the defined values", func(t *testing.T) {
		if err := insertProduct("ok-1", "FILTER", "DAILY"); err != nil {
			t.Fatalf("valid product rejected: %v", err)
		}
		if err := insertProduct("bad-type", "TURKISH", "DAILY"); err == nil {
			t.Fatal("unknown type accepted")
		}
		if err := insertProduct("bad-series", "FILTER", "WEEKLY"); err == nil {
			t.Fatal("unknown series accepted")
		}
	})

	t.Run("[CAT-01] slug must be unique and URL-safe", func(t *testing.T) {
		if err := insertProduct("dup", "FILTER", "DAILY"); err != nil {
			t.Fatal(err)
		}
		if err := insertProduct("dup", "ESPRESSO", "DAILY"); err == nil {
			t.Fatal("duplicate slug accepted")
		}
		for _, bad := range []string{"Has Space", "UPPER", "-lead", "trail-", "a--b", ""} {
			if err := insertProduct(bad, "FILTER", "DAILY"); err == nil {
				t.Fatalf("slug %q accepted", bad)
			}
		}
	})

	t.Run("[CAT-02] variants need positive weight, non-negative integer price, unique weight per product", func(t *testing.T) {
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO products (slug, name, type, series, is_active) VALUES ('v-prod', 'x', 'FILTER', 'DAILY', false) RETURNING id`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		variant := func(sku string, weight int, price int64) error {
			return exec(`INSERT INTO product_variants (product_id, sku, weight_g, price_idr) VALUES ($1, $2, $3, $4)`, id, sku, weight, price)
		}
		if err := variant("v-100", 100, 85000); err != nil {
			t.Fatalf("valid variant rejected: %v", err)
		}
		if err := variant("v-100b", 100, 90000); err == nil {
			t.Fatal("second 100g variant on same product accepted")
		}
		if err := variant("v-0", 0, 1000); err == nil {
			t.Fatal("zero weight accepted")
		}
		if err := variant("v-neg", 50, -1); err == nil {
			t.Fatal("negative price accepted")
		}
		if err := variant("v-100", 200, 1000); err == nil {
			t.Fatal("duplicate sku accepted")
		}
	})

	t.Run("[CAT-09] rest_days_hint cannot be negative", func(t *testing.T) {
		if err := exec(`INSERT INTO products (slug, name, type, series, rest_days_hint) VALUES ('hint-neg', 'x', 'FILTER', 'DAILY', -1)`); err == nil {
			t.Fatal("negative rest_days_hint accepted")
		}
	})

	t.Run("[ADM-01] admin email is stored lower-case and trimmed, and is unique", func(t *testing.T) {
		if err := exec(`INSERT INTO admin_users (email, password_hash) VALUES ('Mixed@Case.com', 'h')`); err == nil {
			t.Fatal("mixed-case email accepted")
		}
		if err := exec(`INSERT INTO admin_users (email, password_hash) VALUES (' a@b.com', 'h')`); err == nil {
			t.Fatal("untrimmed email accepted")
		}
		if err := exec(`INSERT INTO admin_users (email, password_hash) VALUES ('a@b.com', 'h')`); err != nil {
			t.Fatal(err)
		}
		if err := exec(`INSERT INTO admin_users (email, password_hash) VALUES ('a@b.com', 'h')`); err == nil {
			t.Fatal("duplicate email accepted")
		}
	})

	t.Run("[ADM-08] deleting an admin removes their sessions", func(t *testing.T) {
		var adminID string
		if err := pool.QueryRow(ctx, `INSERT INTO admin_users (email, password_hash) VALUES ('s@b.com', 'h') RETURNING id`).Scan(&adminID); err != nil {
			t.Fatal(err)
		}
		if err := exec(`INSERT INTO admin_sessions (admin_id, token_hash, csrf_token, expires_at) VALUES ($1, '\x01', 'c', now())`, adminID); err != nil {
			t.Fatal(err)
		}
		if err := exec(`DELETE FROM admin_users WHERE id = $1`, adminID); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM admin_sessions WHERE admin_id = $1`, adminID).Scan(&n); err != nil || n != 0 {
			t.Fatalf("sessions left: %d, err %v", n, err)
		}
	})
}

func TestMigrationsCycle(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)

	count := func() int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name <> 'goose_db_version'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	if got := count(); got != 19 {
		t.Fatalf("after up: %d tables, want 19", got)
	}
	if err := db.Rollback(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if got := count(); got != 0 {
		t.Fatalf("after down: %d tables, want 0", got)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("re-apply after down: %v", err)
	}
	if got := count(); got != 19 {
		t.Fatalf("after re-up: %d tables, want 19", got)
	}
}
