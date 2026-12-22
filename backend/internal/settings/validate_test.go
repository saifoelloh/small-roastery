package settings_test

import (
	"strconv"
	"strings"
	"testing"

	"smallroastery/internal/settings"
)

func rep(s string, n int) string { return strings.Repeat(s, n) }

func q(s string) string { return strconv.Quote(s) }

type vcase struct {
	name string
	json string
	ok   bool
}

func runCases(t *testing.T, cases []vcase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := settings.ParsePatch([]byte(c.json))
			if err == nil {
				_, err = settings.Normalize(p)
			}
			if c.ok && err != nil {
				t.Fatalf("%s should be accepted, got %v", c.json, err)
			}
			if !c.ok && err == nil {
				t.Fatalf("%s should be rejected", c.json)
			}
		})
	}
}

func intBounds(key string, lo, hi int) []vcase {
	f := func(n int) string { return `{"` + key + `":` + strconv.Itoa(n) + `}` }
	return []vcase{
		{key + " at lower bound", f(lo), true},
		{key + " below lower bound", f(lo - 1), false},
		{key + " at upper bound", f(hi), true},
		{key + " above upper bound", f(hi + 1), false},
	}
}

func TestNumericBounds(t *testing.T) {
	var cases []vcase
	cases = append(cases, intBounds("packaging_tare_g", 0, 5000)...)    // SHP-03: tare >= 0
	cases = append(cases, intBounds("daily_order_cap", 1, 1000)...)     // CAP-01: quota >= 1
	cases = append(cases, intBounds("payment_ttl_hours", 1, 168)...)    // PAY-01
	cases = append(cases, intBounds("rest_days", 0, 30)...)             // INV-12
	cases = append(cases, intBounds("instant_rounding", 1, 100000)...)  // SHP-14
	cases = append(cases, intBounds("claim_extension_hours", 0, 48)...) // PAY-14
	cases = append(cases, intBounds("claim_undo_seconds", 0, 3600)...)  // PAY-17
	cases = append(cases, intBounds("completed_after_days", 1, 60)...)  // ORD-12
	cases = append(cases, intBounds("rate_cache_ttl_h", 1, 168)...)     // SHP-05
	runCases(t, cases)
}

func TestShrinkBounds(t *testing.T) { // INV-12
	var cases []vcase
	for _, k := range []string{"filter", "espresso"} {
		other := map[string]string{"filter": "espresso", "espresso": "filter"}[k]
		mk := func(v string) string { return `{"shrink_default_pct":{"` + k + `":` + v + `,"` + other + `":15}}` }
		cases = append(cases,
			vcase{k + " 0", mk("0"), true},
			vcase{k + " -0.1", mk("-0.1"), false},
			vcase{k + " 50", mk("50"), true},
			vcase{k + " 50.1", mk("50.1"), false},
			vcase{k + " 12.5 fractional", mk("12.5"), true},
		)
	}
	runCases(t, cases)
}

func TestBoxDims(t *testing.T) { // SHP-03
	var cases []vcase
	for _, k := range []string{"length_cm", "width_cm", "height_cm"} {
		mk := func(v string) string {
			d := map[string]string{"length_cm": "10", "width_cm": "10", "height_cm": "10"}
			d[k] = v
			return `{"box_dims":{"length_cm":` + d["length_cm"] + `,"width_cm":` + d["width_cm"] + `,"height_cm":` + d["height_cm"] + `}}`
		}
		cases = append(cases,
			vcase{k + " 1", mk("1"), true}, vcase{k + " 0", mk("0"), false},
			vcase{k + " 200", mk("200"), true}, vcase{k + " 201", mk("201"), false},
		)
	}
	runCases(t, cases)
}

func TestOrderPrefix(t *testing.T) { // ORD-09
	runCases(t, []vcase{
		{"two letters", `{"order_prefix":"AB"}`, true},
		{"six letters", `{"order_prefix":"ABCDEF"}`, true},
		{"one letter", `{"order_prefix":"A"}`, false},
		{"seven letters", `{"order_prefix":"ABCDEFG"}`, false},
		{"lowercase", `{"order_prefix":"ab"}`, false},
		{"digit", `{"order_prefix":"A1"}`, false},
		{"padded", `{"order_prefix":" AB"}`, false},
		{"empty", `{"order_prefix":""}`, false},
	})
}

func TestWhatsapp(t *testing.T) { // NFR-07
	runCases(t, []vcase{
		{"local format", `{"whatsapp_number":"081234567890"}`, true},
		{"plus 62", `{"whatsapp_number":"+6281234567890"}`, true},
		{"62 no plus", `{"whatsapp_number":"6281234567890"}`, true},
		{"separators are tolerated", `{"whatsapp_number":"0812-3456 7890"}`, true},
		{"dots as at checkout", `{"whatsapp_number":"0812.3456.7890"}`, true},
		{"parentheses as at checkout", `{"whatsapp_number":"(0812) 3456-7890"}`, true},
		{"cleared", `{"whatsapp_number":""}`, true},
		{"not 08", `{"whatsapp_number":"071234567890"}`, false},
		{"08 then 0", `{"whatsapp_number":"080234567890"}`, false},
		{"too short", `{"whatsapp_number":"08123456"}`, false},
		{"letters", `{"whatsapp_number":"08123abc7890"}`, false},
		{"too long", `{"whatsapp_number":"0812345678901234"}`, false},
	})
	p, _ := settings.ParsePatch([]byte(`{"whatsapp_number":"0812-3456 7890"}`))
	n, err := settings.Normalize(p)
	if err != nil || n.WhatsappNumber == nil || *n.WhatsappNumber != "+6281234567890" {
		t.Fatalf("whatsapp must be normalized to E.164, got %v %v", n.WhatsappNumber, err)
	}
}

func TestTextLengths(t *testing.T) { // ADM-05
	runCases(t, []vcase{
		{"announcement 500 runes of 2 bytes", `{"announcement":` + q(rep("é", 500)) + `}`, true},
		{"announcement 501", `{"announcement":` + q(rep("a", 501)) + `}`, false},
		{"announcement empty clears", `{"announcement":""}`, true},
		{"pirt 60", `{"pirt_number":` + q(rep("1", 60)) + `}`, true},
		{"pirt 61", `{"pirt_number":` + q(rep("1", 61)) + `}`, false},
		{"pirt empty", `{"pirt_number":""}`, true},
		{"announcement with control char", `{"announcement":"a\u0007b"}`, false},
	})
}

func bank(b, n, a string) string {
	return `{"bank":` + q(b) + `,"account_number":` + q(n) + `,"account_name":` + q(a) + `}`
}

func TestBankAccounts(t *testing.T) { // PAY-01
	one := bank("BCA", "1234567890", "Saipul")
	list := func(items ...string) string { return `{"bank_accounts":[` + strings.Join(items, ",") + `]}` }
	five := []string{one, one, one, one, one}
	runCases(t, []vcase{
		{"one account", list(one), true},
		{"five accounts", list(five...), true},
		{"six accounts", list(append(five, one)...), false},
		{"no accounts", list(), false},
		{"bank 40", list(bank(rep("b", 40), "1234567890", "S")), true},
		{"bank 41", list(bank(rep("b", 41), "1234567890", "S")), false},
		{"bank empty", list(bank("", "1234567890", "S")), false},
		{"bank blank", list(bank("   ", "1234567890", "S")), false},
		{"number 5 digits", list(bank("BCA", "12345", "S")), true},
		{"number 4 digits", list(bank("BCA", "1234", "S")), false},
		{"number 30 digits", list(bank("BCA", rep("1", 30), "S")), true},
		{"number 31 digits", list(bank("BCA", rep("1", 31), "S")), false},
		{"number with letters", list(bank("BCA", "12a4567", "S")), false},
		{"number with spaces and dashes", list(bank("BCA", "123 456-789", "S")), true},
		{"number starting with dash", list(bank("BCA", "-1234567", "S")), false},
		{"name 100", list(bank("BCA", "1234567890", rep("n", 100))), true},
		{"name 101", list(bank("BCA", "1234567890", rep("n", 101))), false},
		{"name empty", list(bank("BCA", "1234567890", "")), false},
		{"second account invalid", list(one, bank("BCA", "1", "S")), false},
	})
}

func TestOrigin(t *testing.T) { // SHP-04
	mk := func(area, addr, post string) string {
		s := `{"origin":{"area_id":` + q(area) + `,"address":` + q(addr)
		if post != "-" {
			s += `,"postal_code":` + q(post)
		}
		return s + `}}`
	}
	runCases(t, []vcase{
		{"valid", mk("A1", "Jl. Kopi 1", "12430"), true},
		{"no postal code", mk("A1", "Jl. Kopi 1", "-"), true},
		{"area empty", mk("", "Jl. Kopi 1", "-"), false},
		{"area 100", mk(rep("a", 100), "x", "-"), true},
		{"area 101", mk(rep("a", 101), "x", "-"), false},
		{"address empty", mk("A1", "", "-"), false},
		{"address 300", mk("A1", rep("a", 300), "-"), true},
		{"address 301", mk("A1", rep("a", 301), "-"), false},
		{"postal 4 digits", mk("A1", "x", "1234"), false},
		{"postal 6 digits", mk("A1", "x", "123456"), false},
		{"postal letters", mk("A1", "x", "12a45"), false},
	})
}

func TestFlatRate(t *testing.T) { // SHP-06
	mk := func(en, cost, label string) string {
		return `{"flat_rate_fallback":{"enabled":` + en + `,"cost_idr":` + cost + `,"label":` + q(label) + `}}`
	}
	runCases(t, []vcase{
		{"enabled with cost", mk("true", "25000", "Flat"), true},
		{"enabled cost 1", mk("true", "1", "Flat"), true},
		{"enabled cost 0 would be silently ignored", mk("true", "0", "Flat"), false},
		{"disabled cost 0", mk("false", "0", "Flat"), true},
		{"cost max", mk("true", "1000000", "Flat"), true},
		{"cost over max", mk("true", "1000001", "Flat"), false},
		{"negative cost", mk("false", "-1", "Flat"), false},
		{"label empty", mk("true", "1000", ""), false},
		{"label 60", mk("true", "1000", rep("l", 60)), true},
		{"label 61", mk("true", "1000", rep("l", 61)), false},
	})
}

func promise(instant, regular string) string {
	return `{"shipping_promise":{"instant":` + instant + `,"regular":` + regular + `}}`
}

func inst(start, end, days string) string {
	return `{"window_start":` + q(start) + `,"window_end":` + q(end) + `,"ship_days":` + days + `}`
}

func reg(cutoff, days string) string { return `{"cutoff":` + q(cutoff) + `,"ship_days":` + days + `}` }

func TestShippingPromise(t *testing.T) { // SHP-11
	okI, okR := inst("08:00", "14:00", "[1,2,3,4,5,6]"), reg("15:00", "[1,2,3,4,5,6]")
	runCases(t, []vcase{
		{"default-like", promise(okI, okR), true},
		{"all seven days", promise(inst("08:00", "14:00", "[1,2,3,4,5,6,7]"), okR), true},
		{"midnight to 23:59", promise(inst("00:00", "23:59", "[1]"), okR), true},
		{"hour 24", promise(inst("08:00", "24:00", "[1]"), okR), false},
		{"minute 60", promise(inst("08:60", "14:00", "[1]"), okR), false},
		{"single digit hour", promise(inst("8:00", "14:00", "[1]"), okR), false},
		{"garbage time", promise(inst("noon", "14:00", "[1]"), okR), false},
		{"window start after end", promise(inst("14:00", "08:00", "[1]"), okR), false},
		{"empty window", promise(inst("08:00", "08:00", "[1]"), okR), false},
		{"one minute window", promise(inst("08:00", "08:01", "[1]"), okR), true},
		{"no instant days", promise(inst("08:00", "14:00", "[]"), okR), false},
		{"day 0", promise(inst("08:00", "14:00", "[0]"), okR), false},
		{"day 8", promise(inst("08:00", "14:00", "[8]"), okR), false},
		{"duplicate day", promise(inst("08:00", "14:00", "[1,1]"), okR), false},
		{"regular cutoff 23:59", promise(okI, reg("23:59", "[1]")), true},
		{"regular cutoff 24:00", promise(okI, reg("24:00", "[1]")), false},
		{"regular no days", promise(okI, reg("15:00", "[]")), false},
		{"regular day 8", promise(okI, reg("15:00", "[8]")), false},
		{"regular duplicate day", promise(okI, reg("15:00", "[2,2]")), false},
	})
}

func TestUniqueCodeRange(t *testing.T) { // PAY-04
	mk := func(a, b, c, d string) string {
		return `{"unique_code_range":{"min":` + a + `,"max":` + b + `,"extended_min":` + c + `,"extended_max":` + d + `}}`
	}
	runCases(t, []vcase{
		{"defaults", mk("101", "999", "1001", "1999"), true},
		{"min equals max", mk("500", "500", "501", "600"), true},
		{"min above max", mk("501", "500", "1001", "1999"), false},
		{"min 0", mk("0", "999", "1001", "1999"), false},
		{"max 9999", mk("101", "9999", "10000", "99999"), true},
		{"max 10000", mk("101", "10000", "10001", "20000"), false},
		{"extended overlaps primary", mk("101", "999", "999", "1999"), false},
		{"extended directly above primary", mk("101", "999", "1000", "1999"), true},
		{"extended below primary", mk("101", "999", "50", "100"), false},
		{"extended min above max", mk("101", "999", "2000", "1999"), false},
		{"extended max 99999", mk("101", "999", "1001", "99999"), true},
		{"extended max 100000", mk("101", "999", "1001", "100000"), false},
	})
}

func TestParsePatchStrict(t *testing.T) { // ADM-05
	runCases(t, []vcase{
		{"known key", `{"store_open":false}`, true},
		{"empty object", `{}`, true},
		{"unknown key", `{"nope":1}`, false},
		{"unknown nested key", `{"origin":{"area_id":"a","address":"b","extra":1}}`, false},
		{"null value", `{"store_open":null}`, false},
		{"wrong type", `{"packaging_tare_g":"5"}`, false},
		{"fractional integer", `{"packaging_tare_g":5.5}`, false},
		{"not an object", `[1]`, false},
		{"trailing garbage", `{"store_open":true} x`, false},
		{"nested key missing would silently zero it", `{"shrink_default_pct":{"filter":10}}`, false},
		{"nested null", `{"shrink_default_pct":{"filter":null,"espresso":15}}`, false},
		{"origin without address", `{"origin":{"area_id":"a"}}`, false},
		{"bank account without name", `{"bank_accounts":[{"bank":"BCA","account_number":"1234567"}]}`, false},
		{"unique range missing extended", `{"unique_code_range":{"min":101,"max":999}}`, false},
		{"promise missing regular", `{"shipping_promise":{"instant":{"window_start":"08:00","window_end":"14:00","ship_days":[1]}}}`, false},
	})
}

func TestNormalizeTrims(t *testing.T) { // ADM-05
	p, err := settings.ParsePatch([]byte(`{"bank_accounts":[` + bank("  BCA ", " 1234567890 ", "  Saipul  ") + `],"announcement":"  Libur  ","pirt_number":" P-1 "}`))
	if err != nil {
		t.Fatal(err)
	}
	n, err := settings.Normalize(p)
	if err != nil {
		t.Fatal(err)
	}
	b := (*n.BankAccounts)[0]
	if b.Bank != "BCA" || b.AccountNumber != "1234567890" || b.AccountName != "Saipul" || *n.Announcement != "Libur" || *n.PirtNumber != "P-1" {
		t.Fatalf("not trimmed: %+v %q %q", b, *n.Announcement, *n.PirtNumber)
	}
}

func TestPromiseConversion(t *testing.T) { // SHP-11
	d := settings.Defaults()
	p, err := d.Promise()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Regular.ShipDays) != 6 || p.Regular.ShipDays[0] != 1 || p.Instant.WindowEnd == 0 {
		t.Fatalf("promise = %+v", p)
	}
	d.ShippingPromise.Regular.ShipDays = []int{7}
	p, _ = d.Promise()
	if p.Regular.ShipDays[0] != 0 {
		t.Fatalf("ISO 7 must be Sunday (0), got %v", p.Regular.ShipDays)
	}
}
