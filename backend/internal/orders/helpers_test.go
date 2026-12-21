package orders_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/orders"
	"smallroastery/internal/testutil"
)

// t0 is 2026-12-22 10:00 in Jakarta.
var t0 = time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)

type fx struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	clk  *clock.Fake
	svc  *orders.Service
	seq  atomic.Int64
}

func newFx(t *testing.T) *fx {
	t.Helper()
	clk := clock.NewFake(t0)
	return &fx{t: t, ctx: context.Background(), pool: testutil.NewMigratedDB(t), clk: clk, svc: orders.NewService(clk)}
}

// order inserts an order directly in the given status with a fresh transfer amount.
func (f *fx) order(status orders.Status) uuid.UUID {
	f.t.Helper()
	n := f.seq.Add(1)
	var id uuid.UUID
	err := f.pool.QueryRow(f.ctx, `
INSERT INTO orders (order_number, tracking_token, status, customer_name, email, email_normalized, phone_e164, address,
    destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr,
    total_weight_g, shipping_snapshot, cap_date, expires_at, paid_at, idempotency_key, courier_class, est_ship_date)
VALUES ($1, $2, $3, 'Budi', 'b@x.id', 'b@x.id', '628111111111', 'Jl. Kopi 1', 'area-1', '12345',
    100000 + $4::bigint, 0, 10000, 123, 110123 + $4::bigint, 500, '{}', DATE '2026-12-22', now() + interval '24 hours',
    CASE WHEN $3 IN ('PAID','PROCESSING','SHIPPED','COMPLETED') THEN TIMESTAMPTZ '2026-12-20 00:00+00' END, $5, 'REGULAR', DATE '2026-12-23')
RETURNING id`, fmt.Sprintf("RST-261222-%04d", n), fmt.Sprintf("%043d", n), string(status), n*1000, fmt.Sprintf("key-%d", n)).Scan(&id)
	if err != nil {
		f.t.Fatalf("insert order: %v", err)
	}
	return id
}

func (f *fx) status(id uuid.UUID) orders.Status {
	f.t.Helper()
	var s string
	if err := f.pool.QueryRow(f.ctx, `SELECT status FROM orders WHERE id = $1`, id).Scan(&s); err != nil {
		f.t.Fatal(err)
	}
	return orders.Status(s)
}

func (f *fx) logCount(id uuid.UUID) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM order_status_logs WHERE order_id = $1`, id).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *fx) paidAt(id uuid.UUID) *time.Time {
	f.t.Helper()
	var p *time.Time
	if err := f.pool.QueryRow(f.ctx, `SELECT paid_at FROM orders WHERE id = $1`, id).Scan(&p); err != nil {
		f.t.Fatal(err)
	}
	return p
}

// transition runs one Transition in its own committed transaction.
func (f *fx) transition(in orders.TransitionInput) (orders.Result, error) {
	f.t.Helper()
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	res, err := f.svc.Transition(f.ctx, tx, in)
	if err != nil {
		_ = tx.Rollback(f.ctx)
		return res, err
	}
	if err := tx.Commit(f.ctx); err != nil {
		f.t.Fatal(err)
	}
	return res, nil
}
