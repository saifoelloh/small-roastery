package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"smallroastery/internal/shipping"
)

var (
	prefixRe  = regexp.MustCompile(`^[A-Z]{2,6}$`)
	accountRe = regexp.MustCompile(`^[0-9][0-9 .-]*[0-9]$`)
	postalRe  = regexp.MustCompile(`^[0-9]{5}$`)
	waRe      = regexp.MustCompile(`^(\+?62|0)8[1-9][0-9]{7,11}$`)
)

// ParsePatch decodes a settings update strictly: unknown keys, nulls, wrong types, and missing
// members of nested objects are rejected. It does not check value ranges; see Normalize.
func ParsePatch(b []byte) (Patch, error) {
	var top map[string]json.RawMessage
	if err := decodeStrict(b, &top); err != nil {
		return Patch{}, invalid("body must be a JSON object: %v", err)
	}
	for k, v := range top {
		if isNull(v) {
			return Patch{}, invalid("%s must not be null", k)
		}
	}
	var p Patch
	if err := decodeStrict(b, &p); err != nil {
		return Patch{}, invalid("%v", err)
	}
	required := map[string][]string{
		"origin":             {"area_id", "address"},
		"box_dims":           {"length_cm", "width_cm", "height_cm"},
		"shrink_default_pct": {"filter", "espresso"},
		"flat_rate_fallback": {"enabled", "cost_idr", "label"},
		"unique_code_range":  {"min", "max", "extended_min", "extended_max"},
	}
	for key, members := range required {
		if raw, ok := top[key]; ok {
			if err := requireMembers(key, raw, members); err != nil {
				return Patch{}, err
			}
		}
	}
	if raw, ok := top["bank_accounts"]; ok {
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return Patch{}, invalid("bank_accounts: %v", err)
		}
		for i, it := range items {
			if err := requireMembers(fmt.Sprintf("bank_accounts[%d]", i), it, []string{"bank", "account_number", "account_name"}); err != nil {
				return Patch{}, err
			}
		}
	}
	if raw, ok := top["shipping_promise"]; ok {
		var sub map[string]json.RawMessage
		if err := json.Unmarshal(raw, &sub); err != nil {
			return Patch{}, invalid("shipping_promise: %v", err)
		}
		for class, members := range map[string][]string{"instant": {"window_start", "window_end", "ship_days"}, "regular": {"cutoff", "ship_days"}} {
			s, ok := sub[class]
			if !ok {
				return Patch{}, invalid("shipping_promise.%s is required", class)
			}
			if err := requireMembers("shipping_promise."+class, s, members); err != nil {
				return Patch{}, err
			}
		}
	}
	return p, nil
}

func isNull(v json.RawMessage) bool { return bytes.Equal(bytes.TrimSpace(v), []byte("null")) }

func decodeStrict(b []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("unexpected data after the JSON value")
	}
	return nil
}

func requireMembers(where string, raw json.RawMessage, members []string) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return invalid("%s must be an object", where)
	}
	for _, k := range members {
		if v, ok := m[k]; !ok || isNull(v) {
			return invalid("%s.%s is required", where, k)
		}
	}
	return nil
}

func cleanText(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func runes(s string) int { return utf8.RuneCountInString(s) }

func inRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return invalid("%s must be between %d and %d", name, lo, hi)
	}
	return nil
}

func text(name, s string, min, max int) error {
	switch {
	case !cleanText(s):
		return invalid("%s has invalid or control characters", name)
	case runes(s) < min:
		return invalid("%s must not be empty", name)
	case runes(s) > max:
		return invalid("%s must be at most %d characters", name, max)
	}
	return nil
}

// Normalize trims and canonicalizes a patch (copying it) and checks every value against its domain.
func Normalize(p Patch) (Patch, error) {
	var out Patch = p
	if p.BankAccounts != nil {
		accts := make([]BankAccount, len(*p.BankAccounts))
		for i, a := range *p.BankAccounts {
			a.Bank, a.AccountNumber, a.AccountName = strings.TrimSpace(a.Bank), strings.TrimSpace(a.AccountNumber), strings.TrimSpace(a.AccountName)
			accts[i] = a
		}
		if len(accts) < 1 || len(accts) > 5 {
			return out, invalid("bank_accounts must have between 1 and 5 entries")
		}
		for i, a := range accts {
			if err := bankAccount(i, a); err != nil {
				return out, err
			}
		}
		out.BankAccounts = &accts
	}
	if p.Origin != nil {
		o := *p.Origin
		o.AreaID, o.Address, o.PostalCode = strings.TrimSpace(o.AreaID), strings.TrimSpace(o.Address), strings.TrimSpace(o.PostalCode)
		if err := text("origin.area_id", o.AreaID, 1, 100); err != nil {
			return out, err
		}
		if err := text("origin.address", o.Address, 1, 300); err != nil {
			return out, err
		}
		if o.PostalCode != "" && !postalRe.MatchString(o.PostalCode) {
			return out, invalid("origin.postal_code must be 5 digits")
		}
		out.Origin = &o
	}
	checks := []struct {
		name   string
		v      *int
		lo, hi int
	}{
		{"packaging_tare_g", p.PackagingTareG, 0, 5000},
		{"payment_ttl_hours", p.PaymentTTLHours, 1, 168},
		{"daily_order_cap", p.DailyOrderCap, 1, 1000},
		{"rest_days", p.RestDays, 0, 30},
		{"claim_extension_hours", p.ClaimExtensionHours, 0, 48},
		{"claim_undo_seconds", p.ClaimUndoSeconds, 0, 3600},
		{"completed_after_days", p.CompletedAfterDays, 1, 60},
		{"rate_cache_ttl_h", p.RateCacheTTLH, 1, 168},
	}
	for _, c := range checks {
		if c.v != nil {
			if err := inRange(c.name, *c.v, c.lo, c.hi); err != nil {
				return out, err
			}
		}
	}
	if p.InstantRounding != nil && (*p.InstantRounding < 1 || *p.InstantRounding > 100000) {
		return out, invalid("instant_rounding must be between 1 and 100000")
	}
	if p.BoxDims != nil {
		d := *p.BoxDims
		for name, v := range map[string]int{"length_cm": d.LengthCM, "width_cm": d.WidthCM, "height_cm": d.HeightCM} {
			if err := inRange("box_dims."+name, v, 1, 200); err != nil {
				return out, err
			}
		}
	}
	if p.ShrinkDefaultPct != nil {
		for name, v := range map[string]float64{"filter": p.ShrinkDefaultPct.Filter, "espresso": p.ShrinkDefaultPct.Espresso} {
			if math.IsNaN(v) || v < 0 || v > 50 {
				return out, invalid("shrink_default_pct.%s must be between 0 and 50", name)
			}
		}
	}
	for _, f := range []struct {
		name string
		in   *string
		out  **string
	}{{"announcement", p.Announcement, &out.Announcement}, {"announcement_en", p.AnnouncementEN, &out.AnnouncementEN}} {
		if f.in == nil {
			continue
		}
		a := strings.TrimSpace(*f.in)
		if err := text(f.name, a, 0, 500); err != nil {
			return out, err
		}
		*f.out = &a
	}
	if p.PirtNumber != nil {
		n := strings.TrimSpace(*p.PirtNumber)
		if err := text("pirt_number", n, 0, 60); err != nil {
			return out, err
		}
		out.PirtNumber = &n
	}
	if p.OrderPrefix != nil && !prefixRe.MatchString(*p.OrderPrefix) {
		return out, invalid("order_prefix must be 2 to 6 capital letters")
	}
	if p.WhatsappNumber != nil {
		n, err := whatsapp(*p.WhatsappNumber)
		if err != nil {
			return out, err
		}
		out.WhatsappNumber = &n
	}
	if p.FlatRateFallback != nil {
		f := *p.FlatRateFallback
		f.Label = strings.TrimSpace(f.Label)
		if err := text("flat_rate_fallback.label", f.Label, 1, 60); err != nil {
			return out, err
		}
		if f.CostIDR < 0 || f.CostIDR > 1_000_000 {
			return out, invalid("flat_rate_fallback.cost_idr must be between 0 and 1000000")
		}
		if f.Enabled && f.CostIDR == 0 {
			return out, invalid("flat_rate_fallback.cost_idr must be above 0 when enabled")
		}
		out.FlatRateFallback = &f
	}
	if p.ShippingPromise != nil {
		if err := promise(*p.ShippingPromise); err != nil {
			return out, err
		}
	}
	if p.UniqueCodeRange != nil {
		if err := uniqueRange(*p.UniqueCodeRange); err != nil {
			return out, err
		}
	}
	return out, nil
}

func bankAccount(i int, a BankAccount) error {
	w := func(f string) string { return fmt.Sprintf("bank_accounts[%d].%s", i, f) }
	if err := text(w("bank"), a.Bank, 1, 40); err != nil {
		return err
	}
	if err := text(w("account_name"), a.AccountName, 1, 100); err != nil {
		return err
	}
	if n := runes(a.AccountNumber); n < 5 || n > 30 || !accountRe.MatchString(a.AccountNumber) {
		return invalid("%s must be 5 to 30 digits (spaces, dots and dashes allowed inside)", w("account_number"))
	}
	return nil
}

// whatsapp accepts Indonesian mobile numbers in local or international form and returns E.164.
func whatsapp(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	s = strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "").Replace(s)
	if !waRe.MatchString(s) {
		return "", invalid("whatsapp_number must be an Indonesian mobile number such as 0812xxxxxxxx or +62812xxxxxxxx")
	}
	s = strings.TrimPrefix(s, "+")
	switch {
	case strings.HasPrefix(s, "62"):
	case strings.HasPrefix(s, "0"):
		s = "62" + s[1:]
	}
	return "+" + s, nil
}

func timeOfDay(name, s string) (shipping.TimeOfDay, error) {
	t, err := shipping.ParseTimeOfDay(s)
	if err != nil {
		return 0, invalid("%s must be a time as HH:MM", name)
	}
	return t, nil
}

func days(name string, ds []int) error {
	if len(ds) < 1 || len(ds) > 7 {
		return invalid("%s must list between 1 and 7 days", name)
	}
	seen := map[int]bool{}
	for _, d := range ds {
		if d < 1 || d > 7 {
			return invalid("%s must use ISO weekdays 1 (Monday) to 7 (Sunday)", name)
		}
		if seen[d] {
			return invalid("%s lists day %d twice", name, d)
		}
		seen[d] = true
	}
	return nil
}

func promise(p ShippingPromise) error {
	start, err := timeOfDay("shipping_promise.instant.window_start", p.Instant.WindowStart)
	if err != nil {
		return err
	}
	end, err := timeOfDay("shipping_promise.instant.window_end", p.Instant.WindowEnd)
	if err != nil {
		return err
	}
	if start >= end {
		return invalid("shipping_promise.instant window must end after it starts")
	}
	if err := days("shipping_promise.instant.ship_days", p.Instant.ShipDays); err != nil {
		return err
	}
	if _, err := timeOfDay("shipping_promise.regular.cutoff", p.Regular.Cutoff); err != nil {
		return err
	}
	return days("shipping_promise.regular.ship_days", p.Regular.ShipDays)
}

func uniqueRange(r UniqueCodeRange) error {
	switch {
	case r.Min < 1 || r.Max > 9999:
		return invalid("unique_code_range min and max must be within 1 and 9999")
	case r.Min > r.Max:
		return invalid("unique_code_range.min must not exceed max")
	case r.ExtendedMin <= r.Max:
		return invalid("unique_code_range.extended_min must be above max")
	case r.ExtendedMax < r.ExtendedMin || r.ExtendedMax > 99999:
		return invalid("unique_code_range.extended_max must be between extended_min and 99999")
	}
	return nil
}
