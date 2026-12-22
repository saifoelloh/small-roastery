// Package settings holds the typed, validated store settings (docs/trd.md section 10).
// Values live one key per row in the settings table; unknown or corrupt rows are ignored.
package settings

import (
	"errors"
	"fmt"
	"time"

	"smallroastery/internal/shipping"
)

// ErrInvalid wraps every rejected value.
var ErrInvalid = errors.New("invalid setting")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

type BankAccount struct {
	Bank          string `json:"bank"`
	AccountNumber string `json:"account_number"`
	AccountName   string `json:"account_name"`
}

type Origin struct {
	AreaID     string `json:"area_id"`
	Address    string `json:"address"`
	PostalCode string `json:"postal_code,omitempty"`
}

type BoxDims struct {
	LengthCM int `json:"length_cm"`
	WidthCM  int `json:"width_cm"`
	HeightCM int `json:"height_cm"`
}

type ShrinkPct struct {
	Filter   float64 `json:"filter"`
	Espresso float64 `json:"espresso"`
}

type FlatRate struct {
	Enabled bool   `json:"enabled"`
	CostIDR int64  `json:"cost_idr"`
	Label   string `json:"label"`
}

// InstantPromise is the INSTANT class window; ShipDays are ISO weekdays (1 = Monday).
type InstantPromise struct {
	WindowStart string `json:"window_start"`
	WindowEnd   string `json:"window_end"`
	ShipDays    []int  `json:"ship_days"`
}

// RegularPromise is the REGULAR class cut-off.
type RegularPromise struct {
	Cutoff   string `json:"cutoff"`
	ShipDays []int  `json:"ship_days"`
}

type ShippingPromise struct {
	Instant InstantPromise `json:"instant"`
	Regular RegularPromise `json:"regular"`
}

type UniqueCodeRange struct {
	Min         int `json:"min"`
	Max         int `json:"max"`
	ExtendedMin int `json:"extended_min"`
	ExtendedMax int `json:"extended_max"`
}

// Snapshot is every setting with defaults applied. JSON names are the setting keys.
type Snapshot struct {
	BankAccounts        []BankAccount   `json:"bank_accounts"`
	Origin              Origin          `json:"origin"`
	PackagingTareG      int             `json:"packaging_tare_g"`
	BoxDims             BoxDims         `json:"box_dims"`
	PaymentTTLHours     int             `json:"payment_ttl_hours"`
	DailyOrderCap       int             `json:"daily_order_cap"`
	ShrinkDefaultPct    ShrinkPct       `json:"shrink_default_pct"`
	RestDays            int             `json:"rest_days"`
	StoreOpen           bool            `json:"store_open"`
	Announcement        string          `json:"announcement"`
	AnnouncementEN      string          `json:"announcement_en"`
	FlatRateFallback    FlatRate        `json:"flat_rate_fallback"`
	ShippingPromise     ShippingPromise `json:"shipping_promise"`
	InstantRounding     int64           `json:"instant_rounding"`
	ClaimExtensionHours int             `json:"claim_extension_hours"`
	ClaimUndoSeconds    int             `json:"claim_undo_seconds"`
	OrderPrefix         string          `json:"order_prefix"`
	WhatsappNumber      string          `json:"whatsapp_number"`
	PirtNumber          string          `json:"pirt_number"`
	CompletedAfterDays  int             `json:"completed_after_days"`
	RateCacheTTLH       int             `json:"rate_cache_ttl_h"`
	UniqueCodeRange     UniqueCodeRange `json:"unique_code_range"`
}

// Patch carries only the keys to change; nested objects and lists replace the stored value whole.
type Patch struct {
	BankAccounts        *[]BankAccount   `json:"bank_accounts,omitempty"`
	Origin              *Origin          `json:"origin,omitempty"`
	PackagingTareG      *int             `json:"packaging_tare_g,omitempty"`
	BoxDims             *BoxDims         `json:"box_dims,omitempty"`
	PaymentTTLHours     *int             `json:"payment_ttl_hours,omitempty"`
	DailyOrderCap       *int             `json:"daily_order_cap,omitempty"`
	ShrinkDefaultPct    *ShrinkPct       `json:"shrink_default_pct,omitempty"`
	RestDays            *int             `json:"rest_days,omitempty"`
	StoreOpen           *bool            `json:"store_open,omitempty"`
	Announcement        *string          `json:"announcement,omitempty"`
	AnnouncementEN      *string          `json:"announcement_en,omitempty"`
	FlatRateFallback    *FlatRate        `json:"flat_rate_fallback,omitempty"`
	ShippingPromise     *ShippingPromise `json:"shipping_promise,omitempty"`
	InstantRounding     *int64           `json:"instant_rounding,omitempty"`
	ClaimExtensionHours *int             `json:"claim_extension_hours,omitempty"`
	ClaimUndoSeconds    *int             `json:"claim_undo_seconds,omitempty"`
	OrderPrefix         *string          `json:"order_prefix,omitempty"`
	WhatsappNumber      *string          `json:"whatsapp_number,omitempty"`
	PirtNumber          *string          `json:"pirt_number,omitempty"`
	CompletedAfterDays  *int             `json:"completed_after_days,omitempty"`
	RateCacheTTLH       *int             `json:"rate_cache_ttl_h,omitempty"`
	UniqueCodeRange     *UniqueCodeRange `json:"unique_code_range,omitempty"`
}

// Defaults returns a fresh snapshot of the built-in values. Bank accounts, origin, WhatsApp and
// PIRT start empty because only the owner knows them.
func Defaults() Snapshot {
	return Snapshot{
		BankAccounts:        []BankAccount{},
		PackagingTareG:      100,
		BoxDims:             BoxDims{LengthCM: 20, WidthCM: 15, HeightCM: 10},
		PaymentTTLHours:     24,
		DailyOrderCap:       20,
		ShrinkDefaultPct:    ShrinkPct{Filter: 15, Espresso: 15},
		StoreOpen:           true,
		FlatRateFallback:    FlatRate{Label: "Tarif flat"},
		ShippingPromise:     ShippingPromise{Instant: InstantPromise{WindowStart: "08:00", WindowEnd: "14:00", ShipDays: []int{1, 2, 3, 4, 5, 6}}, Regular: RegularPromise{Cutoff: "15:00", ShipDays: []int{1, 2, 3, 4, 5, 6}}},
		InstantRounding:     1000,
		ClaimExtensionHours: 6,
		ClaimUndoSeconds:    180,
		OrderPrefix:         "RST",
		CompletedAfterDays:  7,
		RateCacheTTLH:       6,
		UniqueCodeRange:     UniqueCodeRange{Min: 101, Max: 999, ExtendedMin: 1001, ExtendedMax: 1999},
	}
}

// Clone returns a deep copy so cached values cannot be mutated by callers.
func (s Snapshot) Clone() Snapshot {
	s.BankAccounts = append([]BankAccount{}, s.BankAccounts...)
	s.ShippingPromise.Instant.ShipDays = append([]int{}, s.ShippingPromise.Instant.ShipDays...)
	s.ShippingPromise.Regular.ShipDays = append([]int{}, s.ShippingPromise.Regular.ShipDays...)
	return s
}

func weekdays(iso []int) []time.Weekday {
	out := make([]time.Weekday, len(iso))
	for i, d := range iso {
		out[i] = time.Weekday(d % 7) // ISO 7 (Sunday) -> 0
	}
	return out
}

// Promise converts the stored promise to the shipping package's form.
func (s Snapshot) Promise() (shipping.ShippingPromise, error) {
	var p shipping.ShippingPromise
	var err error
	i := s.ShippingPromise.Instant
	if p.Instant.WindowStart, err = shipping.ParseTimeOfDay(i.WindowStart); err != nil {
		return p, fmt.Errorf("instant window start: %w", err)
	}
	if p.Instant.WindowEnd, err = shipping.ParseTimeOfDay(i.WindowEnd); err != nil {
		return p, fmt.Errorf("instant window end: %w", err)
	}
	p.Instant.ShipDays = weekdays(i.ShipDays)
	r := s.ShippingPromise.Regular
	if p.Regular.WindowEnd, err = shipping.ParseTimeOfDay(r.Cutoff); err != nil {
		return p, fmt.Errorf("regular cutoff: %w", err)
	}
	p.Regular.ShipDays = weekdays(r.ShipDays)
	if err := p.Validate(); err != nil {
		return p, fmt.Errorf("shipping promise: %w", err)
	}
	return p, nil
}
