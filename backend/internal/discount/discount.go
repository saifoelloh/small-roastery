// Package discount owns vouchers: validation, atomic usage accounting and admin CRUD (DSC-01..08).
package discount

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/pricing"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid input")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Reason is the rejection reason; values match VoucherInvalidReason in the API contract.
type Reason string

const (
	ReasonNotFound       Reason = "not_found"
	ReasonInactive       Reason = "inactive"
	ReasonNotStarted     Reason = "not_started"
	ReasonExpired        Reason = "expired"
	ReasonMinSpend       Reason = "min_spend"
	ReasonQuotaExhausted Reason = "quota_exhausted"
	ReasonPerBuyerLimit  Reason = "per_buyer_limit"
)

// Fields are the editable attributes of a voucher.
type Fields struct {
	Code           string
	Kind           pricing.DiscountKind
	Percent        *int
	AmountIDR      *int64 // FIXED amount
	MaxDiscountIDR *int64 // cap for PERCENT and SHIPPING; nil on SHIPPING = full shipping cost
	MinSpendIDR    int64
	StartsAt       *time.Time // inclusive
	EndsAt         *time.Time // exclusive: a voucher is expired at EndsAt
	MaxTotalUses   *int
	MaxPerBuyer    *int
	IsActive       bool
}

// Voucher is a stored voucher.
type Voucher struct {
	Fields
	ID        uuid.UUID
	UsedCount int
	CreatedAt time.Time
}

// Input is what Validate, Apply and Retake evaluate. Zero Now means the service clock.
type Input struct {
	Code         string
	Subtotal     int64
	ShippingCost int64
	Email        string
	Phone        string
	Now          time.Time
}

// Result is the outcome of a voucher evaluation.
type Result struct {
	Valid       bool
	Reason      Reason
	DiscountIDR int64
	MinSpendIDR int64 // set with ReasonMinSpend
	VoucherID   uuid.UUID
	// QuotaExtended is set by Retake when max_total_uses had to grow to fit the order; audit it.
	QuotaExtended bool
}
