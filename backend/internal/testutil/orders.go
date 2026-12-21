package testutil

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"smallroastery/internal/dbgen"
)

// OrderParams returns a valid InsertOrder input: subtotal 100000, shipping 10000 (so base 110000) plus the given code,
// with a fresh tracking token and idempotency key.
func OrderParams(number string, code int) dbgen.InsertOrderParams {
	return dbgen.InsertOrderParams{
		OrderNumber:       number,
		TrackingToken:     uuid.NewString() + uuid.NewString(),
		CustomerName:      "Budi",
		Email:             "b@x.id",
		EmailNormalized:   "b@x.id",
		PhoneE164:         "628111111111",
		Address:           "Jl. Kopi 1",
		DestinationAreaID: "area-1",
		PostalCode:        "12345",
		SubtotalIdr:       100000,
		ShippingCostIdr:   10000,
		UniqueCode:        int32(code),
		TransferAmountIdr: 110000 + int64(code),
		TotalWeightG:      500,
		ShippingSnapshot:  []byte("{}"),
		CapDate:           pgtype.Date{Time: time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC), Valid: true},
		ExpiresAt:         time.Date(2026, 12, 23, 3, 0, 0, 0, time.UTC),
		IdempotencyKey:    uuid.NewString(),
		CourierClass:      "REGULAR",
		EstShipDate:       pgtype.Date{Time: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), Valid: true},
		CreatedAt:         time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC),
	}
}

var ensureSeq atomic.Int64

// EnsureOrder inserts a minimal AWAITING_PAYMENT order with the given id unless one exists, so tests of modules
// that point at orders (ledger rows, voucher usages) use a real order instead of a random uuid.
// Each new order gets its own transfer amount, so any number of them can be active at once.
func EnsureOrder(ctx context.Context, db dbgen.DBTX, id uuid.UUID) error {
	n := ensureSeq.Add(1)
	_, err := db.Exec(ctx, `
INSERT INTO orders (id, order_number, tracking_token, status, customer_name, email, email_normalized, phone_e164, address,
    destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr,
    total_weight_g, shipping_snapshot, cap_date, expires_at, idempotency_key, courier_class, est_ship_date)
VALUES ($1::uuid, 'T-' || $1::text, $1::text || $1::text, 'AWAITING_PAYMENT', 'Budi', 'b@x.id', 'b@x.id', '628111111111', 'Jl. Kopi 1',
    'area-1', '12345', 100000, 0, 10000, $2::int, 110000 + $2::bigint, 500, '{}', DATE '2026-12-22', now() + interval '24 hours',
    'ensure-' || $1::text, 'REGULAR', DATE '2026-12-23')
ON CONFLICT (id) DO NOTHING`, id, n)
	if err != nil {
		return fmt.Errorf("ensure order %s: %w", id, err)
	}
	return nil
}
