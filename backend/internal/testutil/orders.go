package testutil

import (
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
