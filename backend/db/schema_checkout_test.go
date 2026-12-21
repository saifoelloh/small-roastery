package db_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"smallroastery/internal/testutil"
)

const noOrder = "00000000-0000-0000-0000-00000000dead"

func sqlState(err error) string {
	if pe, ok := err.(*pgconn.PgError); ok {
		return pe.Code
	}
	return ""
}

// TestCheckoutSchema covers migrations 00301 (deferred order foreign keys) and 00302 (request hash).
func TestCheckoutSchema(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)

	var voucherID, batchID string
	if err := pool.QueryRow(ctx, `INSERT INTO vouchers (code, kind, percent) VALUES ('FKTEST', 'PERCENT', 10) RETURNING id`).Scan(&voucherID); err != nil {
		t.Fatal(err)
	}
	var productID, lotID string
	if err := pool.QueryRow(ctx, `INSERT INTO products (slug, name, type, series, is_active) VALUES ('p-fk', 'x', 'FILTER', 'DAILY', false) RETURNING id`).Scan(&productID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO green_lots (supplier, weight_g, price_per_kg_idr, received_at) VALUES ('s', 10000, 100000, DATE '2026-12-01') RETURNING id`).Scan(&lotID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO roast_batches (green_lot_id, product_id, status, green_g, expected_roasted_g, planned_for)
VALUES ($1, $2, 'PLANNED', 1000, 850, DATE '2026-12-02') RETURNING id`, lotID, productID).Scan(&batchID); err != nil {
		t.Fatal(err)
	}
	s := &orderSeq{t: t, pool: pool}

	insertUsage := func(q interface {
		Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	}, order string) error {
		_, err := q.Exec(ctx, `INSERT INTO voucher_usages (voucher_id, order_id) VALUES ($1, $2)`, voucherID, order)
		return err
	}
	insertReserve := func(q interface {
		Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	}, order string) error {
		_, err := q.Exec(ctx, `INSERT INTO stock_ledger (batch_id, order_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, $2, 'reserve', -5, 0)`, batchID, order)
		return err
	}

	t.Run("[DSC-05] a voucher usage must point at a real order", func(t *testing.T) {
		if err := insertUsage(pool, noOrder); sqlState(err) != "23503" {
			t.Fatalf("usage for a missing order: want foreign_key_violation 23503, got %v", err)
		}
		id, err := s.insert("AWAITING_PAYMENT", 600001)
		if err != nil {
			t.Fatal(err)
		}
		if err := insertUsage(pool, id); err != nil {
			t.Fatalf("usage for an existing order rejected: %v", err)
		}
	})

	t.Run("[CHK-06] a stock ledger order_id must point at a real order", func(t *testing.T) {
		if err := insertReserve(pool, noOrder); sqlState(err) != "23503" {
			t.Fatalf("ledger row for a missing order: want foreign_key_violation 23503, got %v", err)
		}
		id, err := s.insert("AWAITING_PAYMENT", 600002)
		if err != nil {
			t.Fatal(err)
		}
		if err := insertReserve(pool, id); err != nil {
			t.Fatalf("ledger row for an existing order rejected: %v", err)
		}
	})

	t.Run("[CHK-06] the foreign keys are deferred: ledger and usage rows may precede the order inside one transaction", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
		var id string
		if err := tx.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if err := insertReserve(tx, id); err != nil {
			t.Fatalf("ledger row before its order in the same tx: %v", err)
		}
		if err := insertUsage(tx, id); err != nil {
			t.Fatalf("usage before its order in the same tx: %v", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO orders (id, order_number, tracking_token, status, customer_name, email, email_normalized, phone_e164, address,
    destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr,
    total_weight_g, shipping_snapshot, cap_date, expires_at, idempotency_key, courier_class, est_ship_date)
VALUES ($1, 'RST-261222-DEFR', repeat('d', 43), 'AWAITING_PAYMENT', 'Budi', 'b@x.id', 'b@x.id', '628111111111', 'Jl. Kopi 1', 'area-1', '12345',
    100000, 0, 10000, 123, 110123, 500, '{}', DATE '2026-12-22', now() + interval '24 hours', 'key-deferred', 'REGULAR', DATE '2026-12-23')`, id); err != nil {
			t.Fatalf("insert order: %v", err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatalf("commit with ledger, usage and order together: %v", err)
		}
	})

	t.Run("[CHK-06] deferred check fires at commit when the order never appears", func(t *testing.T) {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
		if err := insertReserve(tx, noOrder); err != nil {
			t.Fatalf("deferred insert should pass until commit: %v", err)
		}
		if err := tx.Commit(ctx); sqlState(err) != "23503" {
			t.Fatalf("commit with a dangling ledger row: want 23503, got %v", err)
		}
	})

	t.Run("[CHK-05] orders.request_hash exists, is text, and defaults to empty so older inserts keep working", func(t *testing.T) {
		var typ, def, nullable string
		err := pool.QueryRow(ctx, `SELECT data_type, COALESCE(column_default, ''), is_nullable FROM information_schema.columns
WHERE table_name = 'orders' AND column_name = 'request_hash'`).Scan(&typ, &def, &nullable)
		if err != nil {
			t.Fatalf("request_hash column: %v", err)
		}
		if typ != "text" || nullable != "NO" || def != "''::text" {
			t.Fatalf("request_hash = %s null=%s default=%s, want text NOT NULL DEFAULT ''", typ, nullable, def)
		}
	})
}
