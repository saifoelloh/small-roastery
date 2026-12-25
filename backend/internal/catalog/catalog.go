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
	"unicode/utf8"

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
	InStock  bool // set on public views only (CAT-14)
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
	AvailableG      int    // sellable grams, capped at MaxPublicStockG (CAT-14)
	DescriptionHTML string // Description rendered by the markdown package; never contains raw HTML
	DescriptionText string // Description without markup, for search and meta tags
}

type Filter struct {
	Type          string
	Series        string
	OnlyAvailable bool
}

// MaxPublicStockG is the most grams the public API ever reports for a product (CAT-14); above it the real number stays private.
const MaxPublicStockG = 5000

// Stock is what the inventory knows about a product right now.
type Stock struct {
	Sellable  bool       // roasted stock that can be sold
	SellableG int        // grams of that stock, exact (never shown to the public as is, CAT-14)
	RoastDate *time.Time // roast date of the batch that would be shipped
}

// Availability is implemented by inventory (BE-21); until then the server wires NoStock.
type Availability interface {
	For(ctx context.Context, productID uuid.UUID) (Stock, error)
}

// BatchAvailability answers for many products in one query; the catalog prefers it over Availability.For.
// Products without sellable stock may be absent from the result.
type BatchAvailability interface {
	ForProducts(ctx context.Context, productIDs []uuid.UUID) (map[uuid.UUID]Stock, error)
}

// NoStock reports every product as out of stock.
type NoStock struct{}

func (NoStock) For(context.Context, uuid.UUID) (Stock, error) { return Stock{}, nil }

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func validType(s string) bool   { return s == "FILTER" || s == "ESPRESSO" }
func validSeries(s string) bool { return s == "DAILY" || s == "LIMITED" }

// Input limits (CAT-13); the database repeats them as CHECK constraints and the admin form as HTML attributes.
const (
	maxName        = 120
	maxSlug        = 80
	maxFact        = 80 // origin, process
	maxNotes       = 200
	maxRecipe      = 1000
	maxDescription = 5000
	maxRestDays    = 60
	maxImages      = 8
	maxImagePath   = 200
	maxWeightG     = 10000
	maxPriceIDR    = 100_000_000
)

// normalized trims single-line text and collapses inner whitespace so facets do not split on stray spaces.
func (f Fields) normalized() Fields {
	one := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	f.Name, f.Origin, f.Process, f.TastingNotes = one(f.Name), one(f.Origin), one(f.Process), one(f.TastingNotes)
	f.Slug = strings.TrimSpace(f.Slug)
	return f
}

// cleanText reports whether s is valid UTF-8 without control characters; multiline text may keep \n, \r, and \t.
func cleanText(s string, multiline bool) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if multiline && (r == '\n' || r == '\r' || r == '\t') {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func (f Fields) validate() error {
	text := []struct {
		name      string
		value     string
		max       int
		multiline bool
	}{
		{"name", f.Name, maxName, false}, {"origin", f.Origin, maxFact, false}, {"process", f.Process, maxFact, false},
		{"tasting_notes", f.TastingNotes, maxNotes, false},
		{"brew_recipe", f.BrewRecipe, maxRecipe, true}, {"description", f.Description, maxDescription, true},
	}
	for _, t := range text {
		switch {
		case !cleanText(t.value, t.multiline):
			return invalid("%s has invalid or control characters", t.name)
		case utf8.RuneCountInString(t.value) > t.max:
			return invalid("%s must be at most %d characters", t.name, t.max)
		}
	}
	switch {
	case f.Name == "":
		return invalid("name is required")
	case !slugRe.MatchString(f.Slug) || len(f.Slug) > maxSlug:
		return invalid("slug %q must be lower-case words joined by hyphens, at most %d characters", f.Slug, maxSlug)
	case !validType(f.Type):
		return invalid("type must be FILTER or ESPRESSO")
	case !validSeries(f.Series):
		return invalid("series must be DAILY or LIMITED")
	case f.RestDaysHint != nil && (*f.RestDaysHint < 0 || *f.RestDaysHint > maxRestDays):
		return invalid("rest_days_hint must be between 0 and %d", maxRestDays)
	case len(f.ImagePaths) > maxImages:
		return invalid("image_paths: at most %d photos", maxImages)
	case markdown.Check(f.Description) != nil:
		return invalid("description must be Markdown without raw HTML")
	}
	seen := map[string]bool{}
	for _, p := range f.ImagePaths {
		switch {
		case !strings.HasPrefix(p, "/uploads/") || strings.Contains(p, "..") || len(p) > maxImagePath:
			return invalid("image_paths: %q must be an /uploads/ path of at most %d characters", p, maxImagePath)
		case seen[p]:
			return invalid("image_paths: %q is listed twice", p)
		}
		seen[p] = true
	}
	if f.IsActive {
		var missing []string
		for _, m := range []struct{ name, value string }{{"origin", f.Origin}, {"process", f.Process}, {"tasting_notes", f.TastingNotes}} {
			if m.value == "" {
				missing = append(missing, m.name)
			}
		}
		if len(missing) > 0 {
			return invalid("an active product needs %s (save it as inactive to keep a draft)", strings.Join(missing, ", "))
		}
	}
	return nil
}

func (v VariantInput) validate() error {
	switch {
	case v.WeightG < 1 || v.WeightG > maxWeightG:
		return invalid("weight_g must be between 1 and %d", maxWeightG)
	case v.PriceIDR < 1 || v.PriceIDR > maxPriceIDR:
		return invalid("price_idr must be between 1 and %d", int64(maxPriceIDR))
	}
	return nil
}
