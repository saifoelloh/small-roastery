package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"smallroastery/internal/testutil"
)

func TestOrderAreaLabelColumn(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)
	s := &orderSeq{t: t, pool: pool}
	id, err := s.insert("AWAITING_PAYMENT", 400001)
	if err != nil {
		t.Fatalf("an insert that does not mention area_label must keep working: %v", err)
	}

	t.Run("[ORD-05] area_label is text, NOT NULL, default empty", func(t *testing.T) {
		var typ, nullable string
		var def *string
		if err := pool.QueryRow(ctx, `SELECT data_type, is_nullable, column_default FROM information_schema.columns
WHERE table_name = 'orders' AND column_name = 'area_label'`).Scan(&typ, &nullable, &def); err != nil {
			t.Fatalf("column area_label: %v", err)
		}
		if typ != "text" || nullable != "NO" || def == nil || *def != "''::text" {
			t.Fatalf("type %q nullable %q default %v", typ, nullable, def)
		}
	})
	t.Run("[ORD-05] an order written without a label reads back empty", func(t *testing.T) {
		var got string
		if err := pool.QueryRow(ctx, `SELECT area_label FROM orders WHERE id = $1`, id).Scan(&got); err != nil || got != "" {
			t.Fatalf("area_label = %q, err %v", got, err)
		}
	})
	t.Run("[ORD-05] a label can be stored and read back unchanged", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `UPDATE orders SET area_label = 'Tebet, Jakarta Selatan' WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		var got string
		if err := pool.QueryRow(ctx, `SELECT area_label FROM orders WHERE id = $1`, id).Scan(&got); err != nil || got != "Tebet, Jakarta Selatan" {
			t.Fatalf("area_label = %q, err %v", got, err)
		}
	})
	t.Run("[ORD-05] a NULL label is refused", func(t *testing.T) {
		_, err := pool.Exec(ctx, `UPDATE orders SET area_label = NULL WHERE id = $1`, id)
		pe, ok := err.(*pgconn.PgError)
		if !ok || pe.Code != "23502" {
			t.Fatalf("want not_null_violation, got %v", err)
		}
	})
}
