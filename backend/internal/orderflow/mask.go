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
