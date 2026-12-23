package db_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"smallroastery/internal/testutil"
)

// CAT-01, CAT-13: a product has no roast level; an active product needs only origin, process and tasting notes.
func TestRoastLevelRemoved(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)

	hasRoastColumn := func() (yes bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'products' AND column_name = 'roast_level')`).Scan(&yes); err != nil {
			t.Fatal(err)
		}
		return yes
	}
	constraint := func(name string) (def string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT coalesce((SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid = 'products'::regclass AND conname = $1), '')`, name).Scan(&def); err != nil {
			t.Fatal(err)
		}
		return def
	}
	insert := func(slug, origin, process, notes string, active bool) error {
		_, err := pool.Exec(ctx, `INSERT INTO products (slug, name, type, series, origin, process, tasting_notes, is_active) VALUES ($1, 'x', 'FILTER', 'DAILY', $2, $3, $4, $5)`, slug, origin, process, notes, active)
		return err
	}

	t.Run("[CAT-01] the products table has no roast_level column", func(t *testing.T) {
		if hasRoastColumn() {
			t.Error("products.roast_level still exists")
		}
	})
	t.Run("[CAT-13] the roast level length limit is gone while the other limits stay", func(t *testing.T) {
		if def := constraint("products_roast_level_len"); def != "" {
			t.Errorf("products_roast_level_len still exists: %s", def)
		}
		if def := constraint("products_process_len"); def == "" {
			t.Error("products_process_len is missing; the other limits must stay")
		}
	})
	t.Run("[CAT-13] an active product with origin, process and tasting notes is accepted without a roast level", func(t *testing.T) {
		if err := insert("complete", "Guji", "Washed", "Jasmine", true); err != nil {
			t.Fatalf("active product without a roast level: %v", err)
		}
	})
	t.Run("[CAT-13] an active product is still refused when origin, process or tasting notes is blank; a draft is not", func(t *testing.T) {
		for name, args := range map[string][3]string{
			"origin":        {"", "Washed", "Jasmine"},
			"process":       {"Guji", "  ", "Jasmine"},
			"tasting notes": {"Guji", "Washed", "   "},
		} {
			if err := insert("blank-"+strings.ReplaceAll(name, " ", "-"), args[0], args[1], args[2], true); err == nil {
				t.Errorf("active product with blank %s accepted", name)
			}
		}
		if err := insert("draft", "", "", "", false); err != nil {
			t.Errorf("draft with blank facts: %v", err)
		}
	})
	t.Run("[CAT-13] the completeness rule names no roast level", func(t *testing.T) {
		def := constraint("products_active_complete")
		if def == "" || strings.Contains(def, "roast_level") {
			t.Errorf("products_active_complete = %q", def)
		}
	})
}

// The Down section must work on a database that already holds products, and a later Up must bring the rule back.
func TestRoastLevelMigrationRollback(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)
	exists := func(q string) (yes bool) {
		t.Helper()
		if err := pool.QueryRow(ctx, q).Scan(&yes); err != nil {
			t.Fatal(err)
		}
		return yes
	}
	hasColumn := func() bool {
		return exists(`SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'products' AND column_name = 'roast_level')`)
	}
	if hasColumn() {
		t.Fatal("[CAT-01] roast_level is still there after migrating up")
	}
	for _, q := range []string{
		`INSERT INTO products (slug, name, type, series, origin, process, tasting_notes, is_active) VALUES ('live', 'Live', 'FILTER', 'DAILY', 'Guji', 'Washed', 'Jasmine', true)`,
		`INSERT INTO products (slug, name, type, series, is_active) VALUES ('draft', 'Draft', 'FILTER', 'DAILY', false)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	p, err := goose.NewProvider(goose.DialectPostgres, stdlib.OpenDBFromPool(pool), os.DirFS("migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyVersion(ctx, 600, false); err != nil {
		t.Fatalf("[CAT-01] rolling back migration 00600 on a database with products: %v", err)
	}
	if !hasColumn() {
		t.Error("[CAT-01] roast_level did not come back after the rollback")
	}
	var n int
	var roast string
	if err := pool.QueryRow(ctx, `SELECT count(*), coalesce(max(roast_level), '') FROM products`).Scan(&n, &roast); err != nil || n != 2 || roast != "" {
		t.Errorf("[CAT-01] after the rollback: %d products, roast_level %q, err %v; want both kept with an empty roast level", n, roast, err)
	}

	if _, err := p.ApplyVersion(ctx, 600, true); err != nil {
		t.Fatalf("[CAT-01] applying the migration again: %v", err)
	}
	if hasColumn() {
		t.Error("[CAT-01] roast_level is back after migrating up again")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM products`).Scan(&n); err != nil || n != 2 {
		t.Errorf("[CAT-01] after re-applying: %d products, err %v", n, err)
	}
}
