// Package catalog manages products and weight variants, and builds the public catalog view.
package catalog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // Asia/Jakarta must resolve on hosts without a zoneinfo database

	"github.com/google/uuid"

	"smallroastery/internal/markdown"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid input")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Fields are the editable attributes of a product.
type Fields struct {
	Slug         string
	Name         string
	Description  string
	Type         string // FILTER | ESPRESSO
	Series       string // DAILY | LIMITED
	Origin       string
	Process      string
	RoastLevel   string
	TastingNotes string
	BrewRecipe   string
	RestDaysHint *int
	ImagePaths   []string
	IsArchived   bool
	IsActive     bool
}

type VariantInput struct {
	WeightG  int
	PriceIDR int64
}

type VariantUpdate struct {
	PriceIDR *int64
	IsActive *bool
}

type Variant struct {
	ID       uuid.UUID
	SKU      string
	WeightG  int
	PriceIDR int64
	IsActive bool
}

type Product struct {
	ID uuid.UUID
	Fields
	Variants []Variant
}

// PublicProduct is a product as shown in the storefront.
type PublicProduct struct {
	Product
	Available       bool
	RoastDate       *time.Time
	RoastedDaysAgo  *int
	DescriptionHTML string // Description rendered by the markdown package; never contains raw HTML
	DescriptionText string // Description without markup, for search and meta tags
}

type Filter struct {
	Type          string
	Series        string
	OnlyAvailable bool
}

// Stock is what the inventory knows about a product right now.
type Stock struct {
	Sellable  bool       // roasted stock that can be sold
	RoastDate *time.Time // roast date of the batch that would be shipped
}

// Availability is implemented by inventory (BE-21); until then the server wires NoStock.
type Availability interface {
	For(ctx context.Context, productID uuid.UUID) (Stock, error)
}

// NoStock reports every product as out of stock.
type NoStock struct{}

func (NoStock) For(context.Context, uuid.UUID) (Stock, error) { return Stock{}, nil }

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func validType(s string) bool   { return s == "FILTER" || s == "ESPRESSO" }
func validSeries(s string) bool { return s == "DAILY" || s == "LIMITED" }

func (f Fields) validate() error {
	switch {
	case strings.TrimSpace(f.Name) == "":
		return invalid("name is required")
	case !slugRe.MatchString(f.Slug):
		return invalid("slug %q must be lower-case words joined by hyphens", f.Slug)
	case !validType(f.Type):
		return invalid("type must be FILTER or ESPRESSO")
	case !validSeries(f.Series):
		return invalid("series must be DAILY or LIMITED")
	case f.RestDaysHint != nil && *f.RestDaysHint < 0:
		return invalid("rest_days_hint cannot be negative")
	case markdown.Check(f.Description) != nil:
		return invalid("description must be Markdown without raw HTML")
	}
	for _, p := range f.ImagePaths {
		if !strings.HasPrefix(p, "/uploads/") || strings.Contains(p, "..") {
			return invalid("image path %q must be an /uploads/ path", p)
		}
	}
	return nil
}

func (v VariantInput) validate() error {
	switch {
	case v.WeightG <= 0:
		return invalid("weight_g must be positive")
	case v.PriceIDR <= 0:
		return invalid("price_idr must be positive")
	}
	return nil
}
