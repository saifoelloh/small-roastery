// Package shipping wraps courier-rate providers behind one interface, with cache,
// timeout, flat-rate fallback and the shipping-promise (est_ship_date) rules.
package shipping

import (
	"context"
	"errors"
)

// Class is the courier class of a rate or an order.
type Class string

const (
	ClassInstant Class = "INSTANT"
	ClassRegular Class = "REGULAR"
)

var (
	// ErrProviderUnavailable hides provider-specific error text from callers.
	ErrProviderUnavailable = errors.New("shipping provider unavailable")
	// ErrInvalidInput marks a malformed RateInput.
	ErrInvalidInput = errors.New("invalid shipping input")
	// ErrUnknownArea is returned by the fake for an area it does not know.
	ErrUnknownArea = errors.New("unknown area")
	// ErrLiveNotEnabled is returned by BiteshipProvider until LIVE-01.
	ErrLiveNotEnabled = errors.New("live mode not enabled")
)

type Area struct {
	ID         string
	Name       string
	PostalCode string
	City       string
	Province   string
}

type Dims struct{ LengthCM, WidthCM, HeightCM int }

type Coord struct{ Lat, Lng float64 }

// RateInput: DestCoord is required for instant rates.
type RateInput struct {
	OriginAreaID, DestAreaID string
	WeightG                  int
	Dims                     *Dims
	DestCoord                *Coord
}

type Rate struct {
	Courier    string
	Service    string
	Class      Class
	CostIDR    int64
	ETDText    string
	IsFallback bool
}

type Provider interface {
	SearchAreas(ctx context.Context, query string) ([]Area, error)
	GetRates(ctx context.Context, in RateInput) ([]Rate, error)
}
