package shipping

import (
	_ "embed"
	"encoding/json"
	"strings"
	"sync"
)

// cities.json maps a city or regency name to [centre lat, centre lng, min lat, min lng, max lat, max lng] boxes,
// built by scripts/dev/gen-cities.py from cahyadsn/wilayah (MIT). The storefront carries the same file.
//
//go:embed cities.json
var citiesFile []byte

var cities = sync.OnceValue(func() map[string][][6]float64 {
	var m map[string][][6]float64
	if err := json.Unmarshal(citiesFile, &m); err != nil {
		return nil // every city is then unknown; TestNearCity_SHP10 guards the file
	}
	return m
})

const cityBorderDeg = 0.09 // about 10 km of slack around a city's bounding box

// NearCity reports whether c is in or close to the named city or regency. An unknown name is not refused (SHP-10).
func NearCity(city string, c Coord) bool {
	name := strings.ToLower(strings.TrimSpace(city))
	for _, prefix := range []string{"kabupaten administrasi ", "kota administrasi ", "kabupaten ", "kota "} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			name = rest
			break
		}
	}
	boxes := cities()[name]
	for _, b := range boxes {
		if c.Lat >= b[2]-cityBorderDeg && c.Lat <= b[4]+cityBorderDeg && c.Lng >= b[3]-cityBorderDeg && c.Lng <= b[5]+cityBorderDeg {
			return true
		}
	}
	return len(boxes) == 0
}
