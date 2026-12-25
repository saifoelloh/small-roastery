// Package checkout creates orders atomically: idempotency, store and input checks, shipping rate, daily quota,
// FIFO stock, voucher, unique transfer code (TRD section 6, CHK-01..09, CAP-01..05).
package checkout

import (
	"errors"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/discount"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
)

// Sentinel errors, one per API error code. Every error Create returns for a rejected order is a *Failure that
// matches exactly one of them with errors.Is.
var (
	ErrValidation          = errors.New("validation")
	ErrCaptchaFailed       = errors.New("captcha_failed")
	ErrStoreClosed         = errors.New("store_closed")
	ErrDailyCapFull        = errors.New("daily_cap_full")
	ErrOutOfStock          = errors.New("out_of_stock")
	ErrIdempotencyConflict = errors.New("idempotency_conflict")
	ErrVoucherInvalid      = errors.New("voucher_invalid")
	ErrShippingUnavailable = errors.New("shipping_unavailable")
	ErrUniqueCodeExhausted = errors.New("unique_code_exhausted")
	ErrTotalChanged        = errors.New("total_changed")
)

// Totals are the three amounts a buyer sees before ordering. The unique code is not one of them (CHK-15).
type Totals struct {
	SubtotalIDR, DiscountIDR, ShippingIDR int64
}

// Failure is a rejected order with the detail the API returns.
type Failure struct {
	Kind          error
	Message       string
	Shortages     []Shortage
	VoucherReason discount.Reason
	Totals        *Totals // the amounts the server computes now, set on ErrTotalChanged
}

func (f *Failure) Error() string { return f.Kind.Error() + ": " + f.Message }
func (f *Failure) Unwrap() error { return f.Kind }

// Shortage is one cart line that stock cannot serve. AvailableQty is how many units of that variant the product's
// sellable grams would still cover.
type Shortage struct {
	ProductID, VariantID uuid.UUID
	ProductName          string
	WeightG              int
	RequestedQty         int
	AvailableQty         int
}

// Item is one cart line; lines with the same variant are merged.
type Item struct {
	VariantID uuid.UUID
	Qty       int
}

// Input is a create-order request. There are no price fields on purpose: the server computes every amount, and
// Expected is only compared with its result.
type Input struct {
	IdempotencyKey string
	ClientIP       string
	CaptchaToken   string

	Items        []Item
	CustomerName string
	Phone, Email string

	Address, PostalCode, DestinationAreaID string
	DestLat, DestLng                       *float64

	Courier, Service string
	Class            shipping.Class

	VoucherCode string
	Note        string

	// Expected is what the buyer was shown; nil skips the comparison (CHK-15).
	Expected *Totals
}

// Created is the order as the buyer first sees it.
type Created struct {
	OrderID           uuid.UUID
	TrackingToken     string
	OrderNumber       string
	Status            orders.Status
	SubtotalIDR       int64
	DiscountIDR       int64
	ShippingCostIDR   int64
	UniqueCode        int
	TransferAmountIDR int64
	BankAccounts      []settings.BankAccount
	ExpiresAt         time.Time
	EstShipDate       time.Time
}

// Result is Created plus whether it came from an earlier request with the same Idempotency-Key.
type Result struct {
	Created
	Replayed bool
}
