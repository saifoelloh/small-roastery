package notify

import (
	"bytes"
	"fmt"
	htmltpl "html/template"
	"strconv"
	"strings"
	texttpl "text/template"
	"time"
)

// BankAccount is the transfer destination shown to the buyer.
type BankAccount struct{ Bank, Number, Holder string }

// ItemLine is an order item snapshot. WeightG is the net weight per unit in grams (0 = unknown).
// RoastDate is nil while the roast date is not known yet.
type ItemLine struct {
	Name                 string
	Qty                  int
	WeightG              int
	UnitPrice, LineTotal int64
	RoastDate            *time.Time
}

// EarliestRoastDate is the roast date shown for an item allocated from several batches: the
// oldest one (the conservative freshness claim). Nil when there are no batches or any is unknown.
func EarliestRoastDate(dates []*time.Time) *time.Time {
	var out *time.Time
	for _, d := range dates {
		if d == nil {
			return nil
		}
		if out == nil || d.Before(*out) {
			out = d
		}
	}
	return out
}

// OrderEmailData is the order data the notify package needs; amounts are rupiah.
// ShipAddress and City are accepted but never put in alerts.
type OrderEmailData struct {
	OrderNumber, CustomerName, Email, Lang string
	Items                                  []ItemLine
	Subtotal, Discount, Shipping           int64
	UniqueCode, TransferAmount             int64
	Bank                                   BankAccount
	ExpiresAt                              time.Time
	TrackingURL, Courier, TrackingNo       string
	ShipAddress, City                      string
	PirtNumber                             string // empty = not shown
}

var jakarta = func() *time.Location {
	if l, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		return l
	}
	return time.FixedZone("WIB", 7*3600)
}()

// FormatRupiah mirrors frontend formatRupiah: id-ID uses ".", en-US uses ",".
func FormatRupiah(n int64, lang string) string {
	sep := "."
	if lang == "en" {
		sep = ","
	}
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteString(sep)
		}
		b.WriteRune(r)
	}
	out := "Rp " + b.String()
	if neg {
		out = "Rp -" + b.String()
	}
	return out
}

var monthsID = [...]string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
var monthsEN = [...]string{"Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"}

func fmtDate(t time.Time, lang string) string {
	t = t.In(jakarta)
	if lang == "en" {
		return fmt.Sprintf("%s %d, %d", monthsEN[t.Month()-1], t.Day(), t.Year())
	}
	return fmt.Sprintf("%d %s %d", t.Day(), monthsID[t.Month()-1], t.Year())
}

func fmtDateTime(t time.Time, lang string) string {
	t = t.In(jakarta)
	if lang == "en" {
		h := t.Hour() % 12
		if h == 0 {
			h = 12
		}
		ap := "AM"
		if t.Hour() >= 12 {
			ap = "PM"
		}
		return fmt.Sprintf("%s, %d:%02d %s WIB", fmtDate(t, lang), h, t.Minute(), ap)
	}
	return fmt.Sprintf("%s, %02d.%02d WIB", fmtDate(t, lang), t.Hour(), t.Minute())
}

func normLang(l string) string {
	if l == "en" {
		return "en"
	}
	return "id"
}

type labels struct {
	Hi, Item, Qty, Subtotal, Discount, Shipping, UniqueCode, Total, PayTo, PayBefore, Roasted,
	Track, Courier, Receipt, Footer, ExactNote string
	NetWeight, RoastPending, Storage, Pirt, StorageText string
}

// OWNER-REVIEWABLE (NFR-08): the storage instructions and the wording below are drafts; the owner
// must confirm them, and the legal obligations (PIRT / izin edar label rules) with the authority.
const (
	storageTextID = "Simpan dalam wadah tertutup di tempat sejuk dan kering, jauh dari sinar matahari langsung."
	storageTextEN = "Store in a sealed container in a cool, dry place, away from direct sunlight."
)

type copyText struct {
	Subject, Intro string
}

var labelSet = map[string]labels{
	"id": {"Halo", "Pesanan", "Jumlah", "Subtotal", "Diskon", "Ongkir", "Kode unik", "Total transfer", "Transfer ke", "Bayar sebelum", "Disangrai", "Lacak pesanan", "Kurir", "No. resi", "Terima kasih sudah memesan.", "Transfer tepat sesuai nominal agar pembayaran terverifikasi.",
		"Berat bersih", "dibuat saat dipanggang", "Penyimpanan", "PIRT / izin edar", storageTextID},
	"en": {"Hi", "Order", "Qty", "Subtotal", "Discount", "Shipping", "Unique code", "Transfer total", "Transfer to", "Pay before", "Roasted", "Track your order", "Courier", "Tracking no.", "Thank you for ordering.", "Transfer the exact amount so the payment can be verified.",
		"Net weight", "made when roasted", "Storage", "PIRT / distribution permit no.", storageTextEN},
}

var copySet = map[string]map[string]copyText{
	"id": {
		KindOrderCreated:    {"Pesanan %s diterima", "Terima kasih, pesanan kamu sudah kami terima. Selesaikan pembayaran sebelum batas waktu."},
		KindPaymentReceived: {"Pembayaran pesanan %s diterima", "Pembayaran kamu sudah kami terima. Pesanan segera kami proses."},
		KindShipped:         {"Pesanan %s dikirim", "Pesanan kamu sudah dikirim."},
		KindExpired:         {"Pesanan %s kedaluwarsa", "Pesanan ini kedaluwarsa karena pembayaran belum diterima sebelum batas waktu."},
	},
	"en": {
		KindOrderCreated:    {"Order %s received", "Thank you, we received your order. Please complete payment before the deadline."},
		KindPaymentReceived: {"Payment received for order %s", "Payment received. We are now processing your order."},
		KindShipped:         {"Order %s has shipped", "Your order has shipped."},
		KindExpired:         {"Order %s expired", "This order expired because payment was not received before the deadline."},
	},
}

type viewItem struct{ Name, Qty, Unit, Total, Weight, Roast string }

type view struct {
	L                                         labels
	Intro, Name, Number                       string
	Items                                     []viewItem
	Subtotal, Discount, Shipping, Code, Total string
	HasDiscount                               bool
	ShowPay, ShowTrack, ShowShip, ShowInfo    bool
	Pirt                                      string
	Bank, Account, Holder, Expires            string
	TrackURL, Courier, Resi                   string
}

func buildView(kind string, d OrderEmailData, lang string) view {
	L := labelSet[lang]
	v := view{
		L: L, Intro: copySet[lang][kind].Intro, Name: d.CustomerName, Number: d.OrderNumber,
		Subtotal: FormatRupiah(d.Subtotal, lang), Discount: FormatRupiah(d.Discount, lang),
		Shipping: FormatRupiah(d.Shipping, lang), Code: FormatRupiah(d.UniqueCode, lang),
		Total: FormatRupiah(d.TransferAmount, lang), HasDiscount: d.Discount > 0,
		ShowPay: kind == KindOrderCreated, ShowShip: kind == KindShipped, ShowInfo: kind != KindExpired,
		Pirt:      strings.TrimSpace(d.PirtNumber),
		ShowTrack: d.TrackingURL != "" && kind != KindExpired,
		Bank:      d.Bank.Bank, Account: d.Bank.Number, Holder: d.Bank.Holder,
		Expires:  fmtDateTime(d.ExpiresAt, lang),
		TrackURL: d.TrackingURL, Courier: d.Courier, Resi: d.TrackingNo,
	}
	for _, it := range d.Items {
		vi := viewItem{Name: it.Name, Qty: strconv.Itoa(it.Qty), Unit: FormatRupiah(it.UnitPrice, lang), Total: FormatRupiah(it.LineTotal, lang)}
		if it.WeightG > 0 {
			vi.Weight = strconv.Itoa(it.WeightG) + " g"
		}
		vi.Roast = L.RoastPending
		if it.RoastDate != nil {
			vi.Roast = fmtDate(*it.RoastDate, lang)
		}
		v.Items = append(v.Items, vi)
	}
	return v
}

const textSrc = `{{.L.Hi}} {{.Name}},

{{.Intro}}

{{.L.Item}} {{.Number}}
{{range .Items}}- {{.Name}} x{{.Qty}} @ {{.Unit}} = {{.Total}}
{{if .Weight}}  {{$.L.NetWeight}}: {{.Weight}}
{{end}}{{if $.ShowInfo}}  {{$.L.Roasted}}: {{.Roast}}
{{end}}{{end}}{{if .ShowInfo}}
{{.L.Storage}}: {{.L.StorageText}}
{{if .Pirt}}{{.L.Pirt}}: {{.Pirt}}
{{end}}{{end}}
{{.L.Subtotal}}: {{.Subtotal}}
{{if .HasDiscount}}{{.L.Discount}}: -{{.Discount}}
{{end}}{{.L.Shipping}}: {{.Shipping}}
{{.L.UniqueCode}}: {{.Code}}
{{.L.Total}}: {{.Total}}
{{if .ShowPay}}
{{.L.PayTo}}: {{.Bank}} {{.Account}} ({{.Holder}})
{{.L.PayBefore}}: {{.Expires}}
{{.L.ExactNote}}
{{end}}{{if .ShowShip}}
{{.L.Courier}}: {{.Courier}}
{{.L.Receipt}}: {{.Resi}}
{{end}}{{if .ShowTrack}}
{{.L.Track}}: {{.TrackURL}}
{{end}}
{{.L.Footer}}
`

const htmlSrc = `<p>{{.L.Hi}} {{.Name}},</p>
<p>{{.Intro}}</p>
<h2>{{.L.Item}} {{.Number}}</h2>
<ul>{{range .Items}}<li>{{.Name}} x{{.Qty}} @ {{.Unit}} = {{.Total}}{{if .Weight}}<br>{{$.L.NetWeight}}: {{.Weight}}{{end}}{{if $.ShowInfo}}<br>{{$.L.Roasted}}: {{.Roast}}{{end}}</li>{{end}}</ul>
{{if .ShowInfo}}<p>{{.L.Storage}}: {{.L.StorageText}}{{if .Pirt}}<br>{{.L.Pirt}}: {{.Pirt}}{{end}}</p>{{end}}
<p>{{.L.Subtotal}}: {{.Subtotal}}<br>
{{if .HasDiscount}}{{.L.Discount}}: -{{.Discount}}<br>{{end}}{{.L.Shipping}}: {{.Shipping}}<br>
{{.L.UniqueCode}}: {{.Code}}<br>
<strong>{{.L.Total}}: {{.Total}}</strong></p>
{{if .ShowPay}}<p>{{.L.PayTo}}: {{.Bank}} {{.Account}} ({{.Holder}})<br>
{{.L.PayBefore}}: {{.Expires}}<br>{{.L.ExactNote}}</p>{{end}}
{{if .ShowShip}}<p>{{.L.Courier}}: {{.Courier}}<br>{{.L.Receipt}}: {{.Resi}}</p>{{end}}
{{if .ShowTrack}}<p><a href="{{.TrackURL}}">{{.L.Track}}</a></p>{{end}}
<p>{{.L.Footer}}</p>
`

var (
	textT = texttpl.Must(texttpl.New("t").Parse(textSrc))
	htmlT = htmltpl.Must(htmltpl.New("h").Parse(htmlSrc))
)

func renderEmail(kind string, d OrderEmailData) (Message, error) {
	lang := normLang(d.Lang)
	v := buildView(kind, d, lang)
	var tb, hb bytes.Buffer
	if err := textT.Execute(&tb, v); err != nil {
		return Message{}, err
	}
	if err := htmlT.Execute(&hb, v); err != nil {
		return Message{}, err
	}
	return Message{
		To: d.Email, Subject: fmt.Sprintf(copySet[lang][kind].Subject, d.OrderNumber),
		TextBody: tb.String(), HTMLBody: hb.String(), Kind: kind, Ref: d.OrderNumber,
	}, nil
}

// buildAlert is admin-facing (Indonesian) and carries no buyer name, email or address.
func buildAlert(kind string, d OrderEmailData) Alert {
	total := FormatRupiah(d.TransferAmount, "id")
	text := fmt.Sprintf("Pesanan baru %s, %d item, transfer %s.", d.OrderNumber, len(d.Items), total)
	if kind == KindAlertPaymentClaim {
		text = fmt.Sprintf("Klaim bayar %s, cek mutasi untuk %s.", d.OrderNumber, total)
	}
	return Alert{Kind: kind, Ref: d.OrderNumber, Text: text}
}
