package testutil_test

import (
	"context"
	"testing"

	"smallroastery/internal/testutil"
)

func TestNewDB(t *testing.T) {
	ctx := context.Background()

	t.Run("returns a working Postgres 16 connection", func(t *testing.T) {
		pool := testutil.NewDB(t)
		var v int
		if err := pool.QueryRow(ctx, "SELECT 1").Scan(&v); err != nil || v != 1 {
			t.Fatalf("SELECT 1 = %d, err %v", v, err)
		}
		var ver string
		if err := pool.QueryRow(ctx, "SHOW server_version_num").Scan(&ver); err != nil || ver[:2] != "16" {
			t.Fatalf("server_version_num = %q, err %v", ver, err)
		}
	})

	t.Run("each call gets an isolated database", func(t *testing.T) {
		a := testutil.NewDB(t)
		b := testutil.NewDB(t)
		if _, err := a.Exec(ctx, "CREATE TABLE only_in_a (id int)"); err != nil {
			t.Fatal(err)
		}
		var exists bool
		if err := b.QueryRow(ctx, "SELECT to_regclass('only_in_a') IS NOT NULL").Scan(&exists); err != nil {
			t.Fatal(err)
		}
		if exists {
			t.Fatal("table created in database A is visible in database B")
		}
	})
}
