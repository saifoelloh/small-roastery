// Package pricing holds pure rupiah arithmetic for orders. It must not import
// database or HTTP packages (QA-05).
package pricing

import (
	"errors"
	"fmt"
	"math"
	"math/bits"
)

// ErrInvalid wraps every validation failure.
var ErrInvalid = errors.New("pricing: invalid input")

// Line is one cart line.
type Line struct {
	UnitPriceIDR int64
	Qty          int
}

// DiscountKind is the promo type (DSC-01).
type DiscountKind string

const (
	DiscountPercent  DiscountKind = "PERCENT"
	DiscountFixed    DiscountKind = "FIXED"
	DiscountShipping DiscountKind = "SHIPPING"
)

// DiscountParams describes a promo. Percent is an integer 1..100.
// MaxDiscountIDR is the PERCENT cap; 0 means no cap. ValueIDR is the FIXED
// amount or the SHIPPING subsidy ceiling.
type DiscountParams struct {
	Kind           DiscountKind
	Percent        int64
	MaxDiscountIDR int64
	ValueIDR       int64
}

// Breakdown holds every locked cost component. Base is the amount before the
// unique code; the checkout uses it to choose a collision-free code.
type Breakdown struct {
	Subtotal   int64
	Discount   int64
	Shipping   int64
	Base       int64
	UniqueCode int64
	Transfer   int64
}

// Subtotal sums price x qty over all lines, rejecting qty < 1, negative
// prices and int64 overflow.
func Subtotal(lines []Line) (int64, error) {
	var sum int64
	for i, l := range lines {
		if l.Qty < 1 {
			return 0, fmt.Errorf("%w: line %d qty %d < 1", ErrInvalid, i, l.Qty)
		}
		if l.UnitPriceIDR < 0 {
			return 0, fmt.Errorf("%w: line %d negative price", ErrInvalid, i)
		}
		hi, lo := bits.Mul64(uint64(l.UnitPriceIDR), uint64(l.Qty))
		if hi != 0 || lo > math.MaxInt64 {
			return 0, fmt.Errorf("%w: line %d overflow", ErrInvalid, i)
		}
		var err error
		if sum, err = add(sum, int64(lo)); err != nil {
			return 0, err
		}
	}
	return sum, nil
}

// add returns a+b for non-negative operands, failing on overflow.
func add(a, b int64) (int64, error) {
	if a > math.MaxInt64-b {
		return 0, fmt.Errorf("%w: overflow", ErrInvalid)
	}
	return a + b, nil
}

// Discount returns the promo amount, rounded down. PERCENT and FIXED never
// exceed subtotal; SHIPPING never exceeds the shipping cost (DSC-06).
func Discount(p DiscountParams, subtotal, shipping int64) (int64, error) {
	if subtotal < 0 || shipping < 0 {
		return 0, fmt.Errorf("%w: negative subtotal or shipping", ErrInvalid)
	}
	switch p.Kind {
	case DiscountPercent:
		if p.Percent < 1 || p.Percent > 100 {
			return 0, fmt.Errorf("%w: percent %d outside 1..100", ErrInvalid, p.Percent)
		}
		if p.MaxDiscountIDR < 0 {
			return 0, fmt.Errorf("%w: negative cap", ErrInvalid)
		}
		// floor(subtotal*percent/100) without overflow.
		d := subtotal/100*p.Percent + subtotal%100*p.Percent/100
		if p.MaxDiscountIDR > 0 {
			d = min(d, p.MaxDiscountIDR)
		}
		return d, nil
	case DiscountFixed:
		if p.ValueIDR < 0 {
			return 0, fmt.Errorf("%w: negative value", ErrInvalid)
		}
		return min(p.ValueIDR, subtotal), nil
	case DiscountShipping:
		if p.ValueIDR < 0 {
			return 0, fmt.Errorf("%w: negative value", ErrInvalid)
		}
		return min(p.ValueIDR, shipping), nil
	}
	return 0, fmt.Errorf("%w: unknown kind %q", ErrInvalid, p.Kind)
}

// RoundUpInstantRate rounds cost up to a multiple of rounding (SHP-14).
// rounding <= 0, or a result that would overflow, leaves cost unchanged.
func RoundUpInstantRate(cost, rounding int64) int64 {
	if rounding <= 0 || cost <= 0 {
		return cost
	}
	rem := cost % rounding
	if rem == 0 || cost > math.MaxInt64-(rounding-rem) {
		return cost
	}
	return cost + rounding - rem
}

// ComputeBreakdown validates and combines all components. Base excludes the
// unique code.
func ComputeBreakdown(subtotal, discount, shipping, uniqueCode int64) (Breakdown, error) {
	if subtotal < 0 || discount < 0 || shipping < 0 || uniqueCode < 0 {
		return Breakdown{}, fmt.Errorf("%w: negative component", ErrInvalid)
	}
	gross, err := add(subtotal, shipping)
	if err != nil {
		return Breakdown{}, err
	}
	if discount > gross {
		return Breakdown{}, fmt.Errorf("%w: discount exceeds subtotal plus shipping", ErrInvalid)
	}
	base := gross - discount
	transfer, err := add(base, uniqueCode)
	if err != nil {
		return Breakdown{}, err
	}
	return Breakdown{Subtotal: subtotal, Discount: discount, Shipping: shipping,
		Base: base, UniqueCode: uniqueCode, Transfer: transfer}, nil
}

// TransferAmount is subtotal - discount + shipping + uniqueCode.
func TransferAmount(subtotal, discount, shipping, uniqueCode int64) (int64, error) {
	b, err := ComputeBreakdown(subtotal, discount, shipping, uniqueCode)
	return b.Transfer, err
}

// TotalWeight is the sum of per-line coffee grams plus packaging tare (SHP-03).
func TotalWeight(gramsPerLine []int64, tare int64) (int64, error) {
	if tare < 0 {
		return 0, fmt.Errorf("%w: negative tare", ErrInvalid)
	}
	sum := tare
	for i, g := range gramsPerLine {
		if g < 0 {
			return 0, fmt.Errorf("%w: line %d negative grams", ErrInvalid, i)
		}
		var err error
		if sum, err = add(sum, g); err != nil {
			return 0, err
		}
	}
	return sum, nil
}
