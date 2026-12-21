package discount

import (
	"fmt"
	"regexp"
	"strings"
)

// phoneNational matches the part of an Indonesian mobile number after the country code (CHK-03).
var phoneNational = regexp.MustCompile(`^8[1-9][0-9]{7,11}$`)

// NormalizeEmail trims and lower-cases an email. For Gmail it also drops dots and the +suffix of the
// local part and maps googlemail.com to gmail.com, so aliases count as one buyer (DSC-04).
func NormalizeEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" || strings.ContainsAny(s, " \t\r\n") || strings.Contains(domain, "@") ||
		!strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", fmt.Errorf("%w: malformed email", ErrInvalid)
	}
	if domain == "googlemail.com" {
		domain = "gmail.com"
	}
	if domain == "gmail.com" {
		local, _, _ = strings.Cut(local, "+")
		local = strings.ReplaceAll(local, ".", "")
		if local == "" {
			return "", fmt.Errorf("%w: malformed email", ErrInvalid)
		}
	}
	return local + "@" + domain, nil
}

// NormalizePhone converts an Indonesian mobile number to E.164 digits without the plus sign (62xxx).
func NormalizePhone(s string) (string, error) {
	s = strings.TrimSpace(s)
	s = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(s)
	plus := strings.HasPrefix(s, "+")
	s = strings.TrimPrefix(s, "+")
	for _, r := range s {
		if r < '0' || r > '9' {
			return "", fmt.Errorf("%w: phone has non-digit characters", ErrInvalid)
		}
	}
	var national string
	switch {
	case strings.HasPrefix(s, "62"):
		national = s[2:]
	case strings.HasPrefix(s, "0") && !plus:
		national = s[1:]
	}
	if !phoneNational.MatchString(national) {
		return "", fmt.Errorf("%w: not an Indonesian mobile number", ErrInvalid)
	}
	return "62" + national, nil
}
