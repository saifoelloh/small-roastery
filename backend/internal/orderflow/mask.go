package orderflow

import (
	"strings"
	"unicode/utf8"
)

// MaskPhone keeps only the last four digits (ORD-05).
func MaskPhone(e164 string) string {
	digits := e164
	if len(digits) > 4 {
		digits = digits[len(digits)-4:]
	}
	return "****" + digits
}

// maskAddress is what the public order page shows of the address: "District, City 12810", or only the postal code when
// the order has no area label. The street never appears (ORD-05).
func maskAddress(areaLabel, postalCode string) string {
	return strings.TrimSpace(strings.TrimSpace(areaLabel) + " " + postalCode)
}

// MaskEmail keeps the first character of the local part and the domain: b***@example.com (ORD-05).
func MaskEmail(email string) string {
	local, domain, ok := strings.Cut(email, "@")
	if !ok || domain == "" || local == "" {
		return "***"
	}
	if utf8.RuneCountInString(local) < 2 {
		return "***@" + domain
	}
	r, _ := utf8.DecodeRuneInString(local)
	return string(r) + "***@" + domain
}
