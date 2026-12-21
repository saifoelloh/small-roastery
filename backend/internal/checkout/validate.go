package checkout

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"smallroastery/internal/discount"
	"smallroastery/internal/shipping"
)

const (
	maxLines    = 20
	maxQty      = 20
	maxNameLen  = 100
	maxEmailLen = 254
	minAddress  = 10
	maxAddress  = 500
	maxAreaID   = 100
	maxShipText = 60
	maxVoucher  = 32
	maxNote     = 500
)

var (
	keyRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)
	postalRe = regexp.MustCompile(`^[0-9]{5}$`)
)

// normalized is a validated request: trimmed text, merged cart, normalized buyer identity and the request hash.
type normalized struct {
	in        Input
	items     []Item // merged per variant, in first-seen order
	email     string // trimmed, lower case
	emailNorm string
	phone     string // 62xxx
	voucher   string // upper case, empty when none
	hash      string
}

func fail(kind error, msg string) *Failure { return &Failure{Kind: kind, Message: msg} }

func invalid(format string, args ...any) *Failure {
	return fail(ErrValidation, fmt.Sprintf(format, args...))
}

// clean reports whether s is valid UTF-8 without control characters; multiline text may keep \n, \r and \t.
func clean(s string, multiline bool) bool {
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

func textField(name, s string, minRunes, maxRunes int, multiline bool) (string, error) {
	s = strings.TrimSpace(s)
	if n := utf8.RuneCountInString(s); n < minRunes || n > maxRunes {
		return "", invalid("%s harus %d sampai %d karakter", name, minRunes, maxRunes)
	}
	if !clean(s, multiline) {
		return "", invalid("%s memuat karakter yang tidak diizinkan", name)
	}
	return s, nil
}

// validate checks the shape of a request (CHK-02, CHK-03) without touching the database.
func validate(in Input) (normalized, error) {
	var n normalized
	if !keyRe.MatchString(in.IdempotencyKey) {
		return n, invalid("Idempotency-Key harus 16 sampai 128 karakter A-Z a-z 0-9 _ -")
	}
	var err error
	if n.items, err = mergeItems(in.Items); err != nil {
		return n, err
	}
	n.in = in
	if n.in.CustomerName, err = textField("nama", in.CustomerName, 1, maxNameLen, false); err != nil {
		return n, err
	}
	if n.phone, err = discount.NormalizePhone(in.Phone); err != nil {
		return n, invalid("nomor HP bukan nomor seluler Indonesia")
	}
	email := strings.TrimSpace(in.Email)
	if utf8.RuneCountInString(email) > maxEmailLen || !clean(email, false) {
		return n, invalid("email tidak valid")
	}
	if n.emailNorm, err = discount.NormalizeEmail(email); err != nil {
		return n, invalid("email tidak valid")
	}
	n.email = strings.ToLower(email)
	if n.in.Address, err = textField("alamat", in.Address, minAddress, maxAddress, true); err != nil {
		return n, err
	}
	if n.in.PostalCode = strings.TrimSpace(in.PostalCode); !postalRe.MatchString(n.in.PostalCode) {
		return n, invalid("kode pos harus 5 digit")
	}
	if n.in.DestinationAreaID, err = textField("destination_area_id", in.DestinationAreaID, 1, maxAreaID, false); err != nil {
		return n, err
	}
	if n.in.Courier, err = textField("courier", in.Courier, 1, maxShipText, false); err != nil {
		return n, err
	}
	if n.in.Service, err = textField("service", in.Service, 1, maxShipText, false); err != nil {
		return n, err
	}
	if in.Class != shipping.ClassInstant && in.Class != shipping.ClassRegular {
		return n, invalid("class harus INSTANT atau REGULAR")
	}
	if (in.DestLat == nil) != (in.DestLng == nil) {
		return n, invalid("dest_lat dan dest_lng harus diisi bersamaan")
	}
	if in.DestLat != nil {
		lat, lng := *in.DestLat, *in.DestLng
		if math.IsNaN(lat) || math.IsNaN(lng) || lat < -90 || lat > 90 || lng < -180 || lng > 180 {
			return n, invalid("koordinat di luar jangkauan")
		}
	}
	if in.Class == shipping.ClassInstant && in.DestLat == nil {
		return n, invalid("kurir instan membutuhkan titik koordinat")
	}
	if in.VoucherCode != "" {
		code := strings.ToUpper(strings.TrimSpace(in.VoucherCode))
		if runes := utf8.RuneCountInString(code); runes < 1 || runes > maxVoucher || !clean(code, false) {
			return n, invalid("kode voucher harus 1 sampai %d karakter", maxVoucher)
		}
		n.voucher = code
	}
	if utf8.RuneCountInString(in.Note) > maxNote || !clean(in.Note, true) {
		return n, invalid("catatan maksimal %d karakter", maxNote)
	}
	n.in.Note = strings.TrimSpace(in.Note)
	n.hash = fingerprint(n)
	return n, nil
}

// fingerprint identifies the request body for Idempotency-Key conflicts. The captcha token is left out (it is
// spent on first use) and the cart is ordered by variant, so a retry that reorders lines is still the same request.
func fingerprint(n normalized) string {
	items := slices.Clone(n.items)
	slices.SortFunc(items, func(a, b Item) int { return slices.Compare(a.VariantID[:], b.VariantID[:]) })
	type wireItem struct {
		Variant string `json:"v"`
		Qty     int    `json:"q"`
	}
	wire := make([]wireItem, len(items))
	for i, it := range items {
		wire[i] = wireItem{it.VariantID.String(), it.Qty}
	}
	b, _ := json.Marshal(struct {
		Items                                     []wireItem
		Name, Phone, Email, Address, Postal, Area string
		Lat, Lng                                  *float64
		Courier, Service, Class, Voucher, Note    string
	}{wire, n.in.CustomerName, n.phone, n.email, n.in.Address, n.in.PostalCode, n.in.DestinationAreaID,
		n.in.DestLat, n.in.DestLng, n.in.Courier, n.in.Service, string(n.in.Class), n.voucher, n.in.Note})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// mergeItems validates the cart and merges lines per variant, in first-seen order.
func mergeItems(in []Item) ([]Item, error) {
	if len(in) < 1 || len(in) > maxLines {
		return nil, invalid("items harus 1 sampai %d baris", maxLines)
	}
	qty := map[uuid.UUID]int{}
	var out []Item
	for _, it := range in {
		if it.Qty < 1 || it.Qty > maxQty {
			return nil, invalid("qty harus 1 sampai %d", maxQty)
		}
		if _, seen := qty[it.VariantID]; !seen {
			out = append(out, Item{VariantID: it.VariantID})
		}
		if qty[it.VariantID] += it.Qty; qty[it.VariantID] > maxQty {
			return nil, invalid("qty per varian maksimal %d", maxQty)
		}
	}
	for i := range out {
		out[i].Qty = qty[out[i].VariantID]
	}
	return out, nil
}
