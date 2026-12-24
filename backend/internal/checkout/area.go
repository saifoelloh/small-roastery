package checkout

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"smallroastery/internal/shipping"
	"smallroastery/internal/textutil"
)

const (
	// areaLookupTimeout bounds the best-effort area lookup; checkout never waits longer for a label.
	areaLookupTimeout = 1500 * time.Millisecond
	maxAreaLabel      = 120
)

// lookupArea finds the order's delivery area by its postal code, for the "District, City" label (ORD-05) and the pin check
// (SHP-10). It runs outside any transaction and is best effort: an error, a timeout or no matching area id give the zero Area.
func (s *Service) lookupArea(ctx context.Context, n normalized) shipping.Area {
	areas, err := s.areas.SearchAreas(ctx, n.in.PostalCode)
	if err != nil {
		return shipping.Area{}
	}
	for _, a := range areas {
		if a.ID == n.in.DestinationAreaID {
			return a
		}
	}
	return shipping.Area{}
}

// areaLabel is the district (the first part of the provider's area name) and the city, each shown once. Text that is not
// clean is refused whole, and a long one is cut on a character boundary.
func areaLabel(a shipping.Area) string {
	district, _, _ := strings.Cut(a.Name, ",")
	district, city := strings.TrimSpace(district), strings.TrimSpace(a.City)
	label := district
	switch {
	case city == "":
	case district == "" || strings.EqualFold(district, city):
		label = city
	default:
		label = district + ", " + city
	}
	if !textutil.Clean(label, false) {
		return ""
	}
	if utf8.RuneCountInString(label) > maxAreaLabel {
		label = strings.TrimSpace(string([]rune(label)[:maxAreaLabel]))
	}
	return label
}
