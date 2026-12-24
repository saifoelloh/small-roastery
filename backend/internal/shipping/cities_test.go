package shipping_test

import (
	"testing"

	"smallroastery/internal/shipping"
)

func TestNearCity_SHP10(t *testing.T) {
	cases := []struct {
		name, city string
		lat, lng   float64
		want       bool
	}{
		{"inside", "Jakarta Selatan", -6.2275, 106.854, true},
		{"another city far away", "Jakarta Selatan", -6.893, 107.614, false},
		{"just outside the border", "Jakarta Selatan", -6.2, 106.95, true},
		{"past the tolerance", "Jakarta Selatan", -6.2, 106.97, false},
		{"south slack", "Jakarta Selatan", -6.44, 106.8, true},
		{"past the south slack", "Jakarta Selatan", -6.47, 106.8, false},
		{"west slack", "Jakarta Selatan", -6.28, 106.66, true},
		{"past the west slack", "Jakarta Selatan", -6.28, 106.63, false},
		{"prefixed name", "Kota Jakarta Selatan", -6.893, 107.614, false},
		{"regency sharing the city's name", "Bogor", -6.75, 106.45, true},
		{"unknown city is not refused", "Atlantis", -6.893, 107.614, true},
		{"no city is not refused", "", -6.893, 107.614, true},
	}
	for _, c := range cases {
		t.Run("[SHP-10] "+c.name, func(t *testing.T) {
			if got := shipping.NearCity(c.city, shipping.Coord{Lat: c.lat, Lng: c.lng}); got != c.want {
				t.Fatalf("NearCity(%q, %v, %v) = %v, want %v", c.city, c.lat, c.lng, got, c.want)
			}
		})
	}
}
