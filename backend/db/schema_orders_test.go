package db_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/testutil"
)

// orderSeq makes unique order numbers, tokens and keys inside one test database.
type orderSeq struct {
	t    *testing.T
	pool *pgxpool.Pool
	n    int
}

// insert adds an order whose transfer amount is exactly amount (shipping 10000, unique code 123).
func (s *orderSeq) insert(status string, amount int64) (string, error) {
	s.n++
	var id string
	err := s.pool.QueryRow(context.Background(), `
INSERT INTO orders (order_number, tracking_token, status, customer_name, email, email_normalized, phone_e164, address,
    destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr,
    total_weight_g, shipping_snapshot, cap_date, expires_at, paid_at, idempotency_key, courier_class, est_ship_date)
VALUES ($1, $2, $3, 'Budi', 'b@x.id', 'b@x.id', '628111111111', 'Jl. Kopi 1', 'area-1', '12345',
    $4 - 10000 - 123, 0, 10000, 123, $4, 500, '{}', DATE '2026-12-22', now() + interval '24 hours',
    CASE WHEN $3 IN ('PAID','PROCESSING','SHIPPED','COMPLETED') THEN now() END, $5, 'REGULAR', DATE '2026-12-23')
RETURNING id`,
		fmt.Sprintf("RST-261222-%04d", s.n), fmt.Sprintf("%043d", s.n), status, amount, fmt.Sprintf("key-%d", s.n)).Scan(&id)
	return id, err
}

func constraintOf(err error) string {
	if pe, ok := err.(*pgconn.PgError); ok {
		return pe.ConstraintName
	}
	return ""
}

func TestOrderSchema(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)
	s := &orderSeq{t: t, pool: pool}
	exec := func(q string, args ...any) error {
		_, err := pool.Exec(ctx, q, args...)
		return err
	}

	t.Run("[PAY-02] two active orders cannot share a transfer amount, whichever active status", func(t *testing.T) {
		if _, err := s.insert("AWAITING_PAYMENT", 200001); err != nil {
			t.Fatal(err)
		}
		_, err := s.insert("AWAITING_PAYMENT", 200001)
		if constraintOf(err) != "uq_active_transfer_amount" {
			t.Fatalf("same amount, both AWAITING_PAYMENT: want uq_active_transfer_amount, got %v", err)
		}
		_, err = s.insert("PAYMENT_REVIEW", 200001)
		if constraintOf(err) != "uq_active_transfer_amount" {
			t.Fatalf("AWAITING_PAYMENT vs PAYMENT_REVIEW same amount: want uq_active_transfer_amount, got %v", err)
		}
		if _, err := s.insert("AWAITING_PAYMENT", 200002); err != nil {
			t.Fatalf("different amount must be accepted: %v", err)
		}
	})

	t.Run("[PAY-04] non-active orders do not hold their amount", func(t *testing.T) {
		for i, st := range []string{"PAID", "EXPIRED", "PROCESSING", "SHIPPED", "COMPLETED", "REFUND_REQUIRED", "REFUNDED"} {
			if _, err := s.insert(st, 300001); err != nil {
				t.Fatalf("%d: %s order with amount 300001 rejected: %v", i, st, err)
			}
		}
		// the amount is still free for an active order, and then blocked for a second one
		if _, err := s.insert("AWAITING_PAYMENT", 300001); err != nil {
			t.Fatalf("active order after only inactive ones: %v", err)
		}
		if _, err := s.insert("PAYMENT_REVIEW", 300001); err == nil {
			t.Fatal("second active order with same amount accepted")
		}
	})

	t.Run("[PAY-04] an active order leaving the active set frees the amount", func(t *testing.T) {
		id, err := s.insert("AWAITING_PAYMENT", 310001)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.insert("AWAITING_PAYMENT", 310001); err == nil {
			t.Fatal("setup: duplicate should be rejected while first is active")
		}
		if err := exec(`UPDATE orders SET status = 'EXPIRED' WHERE id = $1`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := s.insert("AWAITING_PAYMENT", 310001); err != nil {
			t.Fatalf("amount not reusable after EXPIRED: %v", err)
		}
	})

	t.Run("[ORD-09] order_number, tracking_token and idempotency_key are unique", func(t *testing.T) {
		if _, err := s.insert("PAID", 400001); err != nil {
			t.Fatal(err)
		}
		dup := func(col string) error {
			return exec(`INSERT INTO orders (order_number, tracking_token, status, customer_name, email, email_normalized, phone_e164, address,
    destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr,
    total_weight_g, shipping_snapshot, cap_date, expires_at, paid_at, idempotency_key, courier_class, est_ship_date)
SELECT CASE WHEN $1 = 'order_number' THEN order_number ELSE 'RST-261222-ZZZZ' END,
       CASE WHEN $1 = 'tracking_token' THEN tracking_token ELSE repeat('z', 43) END,
       status, customer_name, email, email_normalized, phone_e164, address, destination_area_id, postal_code, subtotal_idr,
       discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr, total_weight_g, shipping_snapshot, cap_date,
       expires_at, paid_at, CASE WHEN $1 = 'idempotency_key' THEN idempotency_key ELSE 'other-key' END, courier_class, est_ship_date
FROM orders WHERE transfer_amount_idr = 400001`, col)
		}
		for col, want := range map[string]string{"order_number": "orders_order_number_key", "tracking_token": "orders_tracking_token_key", "idempotency_key": "orders_idempotency_key_key"} {
			if got := constraintOf(dup(col)); got != want {
				t.Fatalf("duplicate %s: constraint %q, want %q", col, got, want)
			}
		}
		if err := dup("none"); err != nil {
			t.Fatalf("copy with all-new keys must work (proves the probe only fails on the duplicated column): %v", err)
		}
	})

	t.Run("[ORD-06] tracking token must carry 256 bits (43+ chars)", func(t *testing.T) {
		if err := exec(`UPDATE orders SET tracking_token = repeat('a', 42) WHERE transfer_amount_idr = 400001 AND order_number = 'RST-261222-ZZZZ'`); err == nil {
			t.Fatal("42-char token accepted")
		}
		if err := exec(`UPDATE orders SET tracking_token = repeat('a', 43) WHERE order_number = 'RST-261222-ZZZZ'`); err != nil {
			t.Fatalf("43-char token rejected: %v", err)
		}
	})

	t.Run("[ORD-01] only the nine statuses exist (no CANCELLED)", func(t *testing.T) {
		for _, st := range []string{"CANCELLED", "PENDING", "awaiting_payment", ""} {
			if _, err := s.insert(st, 500001); err == nil {
				t.Fatalf("status %q accepted", st)
			}
		}
	})

	t.Run("[PAY-01] transfer amount must equal subtotal - discount + shipping + code", func(t *testing.T) {
		if err := exec(`UPDATE orders SET transfer_amount_idr = transfer_amount_idr + 1 WHERE order_number = 'RST-261222-ZZZZ'`); err == nil {
			t.Fatal("amount off by one accepted")
		}
		if err := exec(`UPDATE orders SET discount_idr = 1000, transfer_amount_idr = transfer_amount_idr - 1000 WHERE order_number = 'RST-261222-ZZZZ'`); err != nil {
			t.Fatalf("consistent discount change rejected: %v", err)
		}
		if err := exec(`UPDATE orders SET discount_idr = subtotal_idr + 1, transfer_amount_idr = 1 WHERE order_number = 'RST-261222-ZZZZ'`); err == nil {
			t.Fatal("discount above subtotal accepted")
		}
	})

	t.Run("[PAY-01] unique code stays inside 1..99999", func(t *testing.T) {
		for _, code := range []int{0, 100000, -5} {
			if err := exec(`UPDATE orders SET unique_code = $1, transfer_amount_idr = subtotal_idr - discount_idr + shipping_cost_idr + $1 WHERE order_number = 'RST-261222-ZZZZ'`, code); err == nil {
				t.Fatalf("code %d accepted", code)
			}
		}
	})

	t.Run("[ORD-02] paid statuses require paid_at", func(t *testing.T) {
		if err := exec(`UPDATE orders SET status = 'PAID', paid_at = NULL WHERE order_number = 'RST-261222-ZZZZ'`); err == nil {
			t.Fatal("PAID without paid_at accepted")
		}
		if err := exec(`UPDATE orders SET status = 'EXPIRED', paid_at = NULL WHERE order_number = 'RST-261222-ZZZZ'`); err != nil {
			t.Fatalf("EXPIRED without paid_at rejected: %v", err)
		}
	})

	t.Run("[ORD-08] items snapshot price and weight; line total must equal unit price x quantity", func(t *testing.T) {
		var orderID, productID, variantID string
		if err := pool.QueryRow(ctx, `SELECT id FROM orders WHERE order_number = 'RST-261222-0001'`).Scan(&orderID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO products (slug, name, type, series, is_active) VALUES ('p-ord', 'x', 'FILTER', 'DAILY', false) RETURNING id`).Scan(&productID); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO product_variants (product_id, sku, weight_g, price_idr) VALUES ($1, 'sku-ord', 250, 90000) RETURNING id`, productID).Scan(&variantID); err != nil {
			t.Fatal(err)
		}
		item := func(unit int64, qty int, line int64) error {
			return exec(`INSERT INTO order_items (order_id, variant_id, name_snapshot, weight_g_snapshot, unit_price_idr, quantity, line_total_idr)
VALUES ($1, $2, 'Kopi', 250, $3, $4, $5)`, orderID, variantID, unit, qty, line)
		}
		if err := item(90000, 2, 180000); err != nil {
			t.Fatalf("valid item rejected: %v", err)
		}
		if err := item(90000, 2, 180001); err == nil {
			t.Fatal("wrong line total accepted")
		}
		if err := item(90000, 0, 0); err == nil {
			t.Fatal("zero quantity accepted")
		}
		if err := item(-1, 1, -1); err == nil {
			t.Fatal("negative price accepted")
		}
		if err := exec(`INSERT INTO order_items (order_id, variant_id, name_snapshot, weight_g_snapshot, unit_price_idr, quantity, line_total_idr)
VALUES ('00000000-0000-0000-0000-000000000000', $1, 'Kopi', 250, 1, 1, 1)`, variantID); err == nil {
			t.Fatal("item for a missing order accepted")
		}

		t.Run("allocations", func(t *testing.T) {
			var itemID, lotID, batchID string
			if err := pool.QueryRow(ctx, `SELECT id FROM order_items WHERE order_id = $1`, orderID).Scan(&itemID); err != nil {
				t.Fatal(err)
			}
			if err := pool.QueryRow(ctx, `INSERT INTO green_lots (supplier, weight_g, price_per_kg_idr, received_at) VALUES ('s', 10000, 100000, DATE '2026-12-01') RETURNING id`).Scan(&lotID); err != nil {
				t.Fatal(err)
			}
			if err := pool.QueryRow(ctx, `INSERT INTO roast_batches (green_lot_id, product_id, status, green_g, expected_roasted_g, planned_for)
VALUES ($1, $2, 'PLANNED', 1000, 850, DATE '2026-12-02') RETURNING id`, lotID, productID).Scan(&batchID); err != nil {
				t.Fatal(err)
			}
			alloc := func(item, batch string, g int) error {
				return exec(`INSERT INTO order_item_allocations (order_item_id, batch_id, grams) VALUES ($1, $2, $3)`, item, batch, g)
			}
			if err := alloc(itemID, batchID, 500); err != nil {
				t.Fatalf("valid allocation rejected: %v", err)
			}
			if err := alloc(itemID, batchID, 100); err == nil {
				t.Fatal("second allocation row for same item+batch accepted")
			}
			if err := alloc(itemID, "00000000-0000-0000-0000-000000000000", 100); err == nil {
				t.Fatal("allocation for missing batch accepted")
			}
			if err := alloc("00000000-0000-0000-0000-000000000000", batchID, 100); err == nil {
				t.Fatal("allocation for missing item accepted")
			}
			var b2 string
			if err := pool.QueryRow(ctx, `INSERT INTO roast_batches (green_lot_id, product_id, status, green_g, expected_roasted_g, planned_for)
VALUES ($1, $2, 'PLANNED', 1000, 850, DATE '2026-12-03') RETURNING id`, lotID, productID).Scan(&b2); err != nil {
				t.Fatal(err)
			}
			if err := alloc(itemID, b2, 0); err == nil {
				t.Fatal("zero grams accepted")
			}
			if err := alloc(itemID, b2, 50); err != nil {
				t.Fatalf("one item may span batches: %v", err)
			}
		})
	})

	t.Run("[CAP-04] daily_order_counter never goes negative", func(t *testing.T) {
		if err := exec(`INSERT INTO daily_order_counter (cap_date, count) VALUES (DATE '2026-12-22', 0)`); err != nil {
			t.Fatalf("zero rejected: %v", err)
		}
		if err := exec(`UPDATE daily_order_counter SET count = count - 1 WHERE cap_date = DATE '2026-12-22'`); err == nil {
			t.Fatal("decrement below zero accepted")
		}
		if err := exec(`INSERT INTO daily_order_counter (cap_date, count) VALUES (DATE '2026-12-23', -1)`); err == nil {
			t.Fatal("negative insert accepted")
		}
		if err := exec(`INSERT INTO daily_order_counter (cap_date, count) VALUES (DATE '2026-12-22', 1)`); err == nil {
			t.Fatal("duplicate cap_date accepted")
		}
	})

	t.Run("[ORD-02] status log records from, to and actor; from may be NULL only for creation", func(t *testing.T) {
		var orderID string
		if err := pool.QueryRow(ctx, `SELECT id FROM orders WHERE order_number = 'RST-261222-0001'`).Scan(&orderID); err != nil {
			t.Fatal(err)
		}
		log := func(from *string, to, actor string) error {
			return exec(`INSERT INTO order_status_logs (order_id, from_status, to_status, actor, note) VALUES ($1, $2, $3, $4, '')`, orderID, from, to, actor)
		}
		aw := "AWAITING_PAYMENT"
		if err := log(nil, "AWAITING_PAYMENT", "BUYER"); err != nil {
			t.Fatalf("creation log rejected: %v", err)
		}
		if err := log(&aw, "PAID", "ADMIN"); err != nil {
			t.Fatalf("transition log rejected: %v", err)
		}
		if err := log(&aw, "PAID", "ROBOT"); err == nil {
			t.Fatal("unknown actor accepted")
		}
		if err := log(&aw, "CANCELLED", "ADMIN"); err == nil {
			t.Fatal("CANCELLED to_status accepted")
		}
		bad := "CANCELLED"
		if err := log(&bad, "PAID", "ADMIN"); err == nil {
			t.Fatal("CANCELLED from_status accepted")
		}
	})

	t.Run("[SHP-04] one shipment per order with a known provider", func(t *testing.T) {
		var orderID string
		if err := pool.QueryRow(ctx, `SELECT id FROM orders WHERE order_number = 'RST-261222-0001'`).Scan(&orderID); err != nil {
			t.Fatal(err)
		}
		ship := func(provider string) error {
			return exec(`INSERT INTO shipments (order_id, provider, courier, service, tracking_number, shipped_at) VALUES ($1, $2, 'jne', 'reg', 'AWB1', now())`, orderID, provider)
		}
		if err := ship("DHL"); err == nil {
			t.Fatal("unknown provider accepted")
		}
		if err := ship("MANUAL"); err != nil {
			t.Fatalf("MANUAL rejected: %v", err)
		}
		if err := ship("BITESHIP"); err == nil {
			t.Fatal("second shipment for the same order accepted")
		}
	})
}
