package notify_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"smallroastery/internal/notify"
)

var jkt = time.FixedZone("WIB", 7*3600)

func sample(lang string) notify.OrderEmailData {
	roast := time.Date(2026, 12, 18, 0, 0, 0, 0, jkt)
	return notify.OrderEmailData{
		OrderNumber: "SR-0042", CustomerName: "Budi", Email: "budi@example.com", Lang: lang,
		Items:    []notify.ItemLine{{Name: "Gayo Natural 250g", Qty: 2, UnitPrice: 60000, LineTotal: 120000, RoastDate: &roast}},
		Subtotal: 120000, Discount: 10000, Shipping: 15000, UniqueCode: 456, TransferAmount: 125456,
		Bank:        notify.BankAccount{Bank: "BCA", Number: "1234567890", Holder: "Roastery"},
		ExpiresAt:   time.Date(2026, 12, 21, 20, 30, 0, 0, time.UTC), // 03:30 WIB next day
		TrackingURL: "https://shop.example/track/abc", Courier: "JNE", TrackingNo: "RESI999",
		ShipAddress: "Jl. Rahasia No. 7, Bandung", City: "Bandung",
	}
}

type env struct {
	m *notify.FakeMailer
	a *notify.FakeAlerter
	s *notify.MemoryOutbox
	n *notify.Notifier
}

func newEnv() env {
	m, a, s := notify.NewFakeMailer(), notify.NewFakeAlerter(), notify.NewMemoryOutbox()
	return env{m, a, s, notify.NewNotifier(m, a, s, "admin@example.com")}
}

func TestNTF01_OrderCreated_IDAndEN(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	if err := e.n.SendOrderCreated(ctx, sample("id")); err != nil {
		t.Fatal(err)
	}
	if err := e.n.SendOrderCreated(ctx, sample("en")); err != nil {
		t.Fatal(err)
	}
	got := e.m.Sent()
	if len(got) != 2 {
		t.Fatalf("sent %d", len(got))
	}
	id, en := got[0], got[1]
	if id.To != "budi@example.com" || id.Kind != notify.KindOrderCreated || id.Ref != "SR-0042" {
		t.Fatalf("meta: %+v", id)
	}
	for _, c := range []string{"Rp 125.456", "1234567890", "https://shop.example/track/abc", "22 Des 2026", "03.30", "Gayo Natural 250g"} {
		if !strings.Contains(id.TextBody, c) {
			t.Errorf("id text missing %q:\n%s", c, id.TextBody)
		}
	}
	if !strings.Contains(id.HTMLBody, "Rp 125.456") || !strings.Contains(id.HTMLBody, "https://shop.example/track/abc") {
		t.Errorf("id html: %s", id.HTMLBody)
	}
	if !strings.Contains(id.Subject, "SR-0042") || !strings.Contains(id.TextBody, "Terima kasih") {
		t.Errorf("id wording: %s / %s", id.Subject, id.TextBody)
	}
	for _, c := range []string{"Rp 125,456", "Thank you", "Dec 22, 2026", "Roasted"} {
		if !strings.Contains(en.TextBody, c) {
			t.Errorf("en text missing %q:\n%s", c, en.TextBody)
		}
	}
	if strings.Contains(en.TextBody, "Terima kasih") || strings.Contains(en.TextBody, "Rp 125.456") {
		t.Errorf("en leaked id: %s", en.TextBody)
	}
	if strings.Contains(id.TextBody, "Thank you") {
		t.Errorf("id leaked en")
	}
	if !strings.Contains(id.TextBody, "18 Des 2026") {
		t.Errorf("roast date missing: %s", id.TextBody)
	}
	if e.s.Count(notify.StatusSent) != 2 {
		t.Errorf("outbox sent=%d", e.s.Count(notify.StatusSent))
	}
}

func TestNTF01_UnknownLangFallsBackToID(t *testing.T) {
	e := newEnv()
	_ = e.n.SendOrderCreated(context.Background(), sample("xx"))
	if !strings.Contains(e.m.Sent()[0].TextBody, "Rp 125.456") {
		t.Fatal("fallback not id")
	}
}

func TestNTF01_HTMLEscapesBuyerName(t *testing.T) {
	e := newEnv()
	d := sample("en")
	d.CustomerName = `<script>alert(1)</script>`
	d.Items[0].Name = `<img src=x onerror=1>`
	_ = e.n.SendOrderCreated(context.Background(), d)
	m := e.m.Sent()[0]
	if strings.Contains(m.HTMLBody, "<script>") || strings.Contains(m.HTMLBody, "<img src=x") {
		t.Fatalf("unescaped html: %s", m.HTMLBody)
	}
	if !strings.Contains(m.HTMLBody, "&lt;script&gt;") {
		t.Fatalf("expected escaped: %s", m.HTMLBody)
	}
	if !strings.Contains(m.TextBody, "<script>") {
		t.Fatalf("text should stay literal")
	}
}

func TestNTF02_PaymentReceived(t *testing.T) {
	e := newEnv()
	_ = e.n.SendPaymentReceived(context.Background(), sample("id"))
	_ = e.n.SendPaymentReceived(context.Background(), sample("en"))
	g := e.m.Sent()
	if g[0].Kind != notify.KindPaymentReceived || !strings.Contains(g[0].TextBody, "Pembayaran") || !strings.Contains(g[0].TextBody, "Rp 125.456") {
		t.Errorf("id: %+v", g[0])
	}
	if !strings.Contains(g[1].TextBody, "Payment") || !strings.Contains(g[1].TextBody, "Rp 125,456") {
		t.Errorf("en: %+v", g[1])
	}
}

func TestNTF03_Shipped(t *testing.T) {
	e := newEnv()
	_ = e.n.SendShipped(context.Background(), sample("id"))
	_ = e.n.SendShipped(context.Background(), sample("en"))
	g := e.m.Sent()
	for i, m := range g {
		if m.Kind != notify.KindShipped || !strings.Contains(m.TextBody, "JNE") || !strings.Contains(m.TextBody, "RESI999") || !strings.Contains(m.TextBody, "https://shop.example/track/abc") || !strings.Contains(m.HTMLBody, "RESI999") {
			t.Errorf("%d: %+v", i, m)
		}
	}
	if !strings.Contains(g[0].TextBody, "dikirim") || !strings.Contains(g[1].TextBody, "shipped") {
		t.Errorf("wording")
	}
}

func TestNTF04_Expired(t *testing.T) {
	e := newEnv()
	_ = e.n.SendExpired(context.Background(), sample("id"))
	_ = e.n.SendExpired(context.Background(), sample("en"))
	g := e.m.Sent()
	if g[0].Kind != notify.KindExpired || !strings.Contains(g[0].TextBody, "kedaluwarsa") || !strings.Contains(g[1].TextBody, "expired") {
		t.Errorf("%+v", g)
	}
}

func TestNTF05_MailerFailureRecordedNotReturned(t *testing.T) {
	e := newEnv()
	e.m.SetFail(errors.New("resend: 503 service unavailable"))
	if err := e.n.SendOrderCreated(context.Background(), sample("id")); err != nil {
		t.Fatalf("must not fail caller: %v", err)
	}
	if len(e.m.Sent()) != 0 {
		t.Fatal("failed send recorded as sent")
	}
	ents := e.s.List()
	if len(ents) != 1 || ents[0].Status != notify.StatusFailed || !strings.Contains(ents[0].Error, "503") || ents[0].Kind != notify.KindOrderCreated || ents[0].Ref != "SR-0042" {
		t.Fatalf("entries: %+v", ents)
	}
}

func TestNTF05_ErrorTruncated(t *testing.T) {
	e := newEnv()
	e.m.SetFail(errors.New(strings.Repeat("x", 1000)))
	_ = e.n.SendShipped(context.Background(), sample("id"))
	if l := len(e.s.List()[0].Error); l == 0 || l > 200 {
		t.Fatalf("len %d", l)
	}
}

func TestNTF05_ResendSendsAndUpdatesStatus(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	e.m.SetFail(errors.New("down"))
	_ = e.n.SendOrderCreated(ctx, sample("en"))
	id := e.s.List()[0].ID
	// still failing: stays FAILED, error returned
	if err := e.n.Resend(ctx, id); err == nil {
		t.Fatal("expected error while still down")
	}
	if e.s.List()[0].Status != notify.StatusFailed {
		t.Fatal("should stay failed")
	}
	e.m.SetFail(nil)
	if err := e.n.Resend(ctx, id); err != nil {
		t.Fatal(err)
	}
	ent := e.s.List()[0]
	if ent.Status != notify.StatusSent || ent.Error != "" || ent.Attempts != 3 {
		t.Fatalf("%+v", ent)
	}
	s := e.m.Sent()
	if len(s) != 1 || s[0].To != "budi@example.com" || !strings.Contains(s[0].TextBody, "Rp 125,456") {
		t.Fatalf("%+v", s)
	}
	if err := e.n.Resend(ctx, id); err == nil {
		t.Fatal("resend of SENT must be rejected")
	}
	if len(e.m.Sent()) != 1 {
		t.Fatal("duplicate send")
	}
	if err := e.n.Resend(ctx, 9999); err == nil {
		t.Fatal("unknown id must error")
	}
}

func TestNTF07_AlertNewOrder_NoAddress(t *testing.T) {
	e := newEnv()
	if err := e.n.AlertNewOrder(context.Background(), sample("id")); err != nil {
		t.Fatal(err)
	}
	a := e.a.Sent()
	if len(a) != 1 || a[0].Kind != notify.KindAlertNewOrder || a[0].Ref != "SR-0042" {
		t.Fatalf("%+v", a)
	}
	if !strings.Contains(a[0].Text, "SR-0042") || !strings.Contains(a[0].Text, "Rp 125.456") {
		t.Errorf("text: %s", a[0].Text)
	}
	for _, leak := range []string{"Jl. Rahasia", "Bandung", "budi@example.com", "Budi"} {
		if strings.Contains(a[0].Text, leak) {
			t.Errorf("alert leaks %q: %s", leak, a[0].Text)
		}
	}
	if e.s.Count(notify.StatusSent) != 1 {
		t.Fatal("outbox")
	}
}

func TestNTF07_AlertFailureRecordedAndResendable(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	e.a.SetFail(errors.New("telegram down"))
	if err := e.n.AlertNewOrder(ctx, sample("id")); err != nil {
		t.Fatal(err)
	}
	ents := e.s.List()
	if len(ents) != 1 || ents[0].Status != notify.StatusFailed {
		t.Fatalf("%+v", ents)
	}
	e.a.SetFail(nil)
	if err := e.n.Resend(ctx, ents[0].ID); err != nil {
		t.Fatal(err)
	}
	if len(e.a.Sent()) != 1 || e.s.List()[0].Status != notify.StatusSent {
		t.Fatal("alert resend")
	}
}

func TestNTF09_AlertPaymentClaim_NoAddress(t *testing.T) {
	e := newEnv()
	_ = e.n.AlertPaymentClaim(context.Background(), sample("en"))
	a := e.a.Sent()
	if len(a) != 1 || a[0].Kind != notify.KindAlertPaymentClaim {
		t.Fatalf("%+v", a)
	}
	if !strings.Contains(a[0].Text, "Rp 125.456") || !strings.Contains(a[0].Text, "SR-0042") {
		t.Errorf("text: %s", a[0].Text)
	}
	for _, leak := range []string{"Jl. Rahasia", "Bandung", "budi@example.com", "Budi", "Gayo"} {
		if strings.Contains(a[0].Text, leak) {
			t.Errorf("leaks %q", leak)
		}
	}
}

func TestNTF01_FormatRupiah(t *testing.T) {
	cases := []struct {
		n    int64
		lang string
		want string
	}{{123456, "id", "Rp 123.456"}, {123456, "en", "Rp 123,456"}, {999, "id", "Rp 999"}, {1000, "en", "Rp 1,000"}, {0, "id", "Rp 0"}, {1234567890, "id", "Rp 1.234.567.890"}}
	for _, c := range cases {
		if got := notify.FormatRupiah(c.n, c.lang); got != c.want {
			t.Errorf("%d %s: %q want %q", c.n, c.lang, got, c.want)
		}
	}
}

func TestNTF01_ProviderMode(t *testing.T) {
	m, a, err := notify.NewProviders("fake")
	if err != nil || m == nil || a == nil {
		t.Fatalf("fake: %v", err)
	}
	if _, ok := m.(*notify.FakeMailer); !ok {
		t.Fatal("not fake mailer")
	}
	if _, _, err := notify.NewProviders(""); err != nil {
		t.Fatalf("empty defaults to fake: %v", err)
	}
	if _, _, err := notify.NewProviders("live"); err == nil || !strings.Contains(err.Error(), "live mode not enabled") {
		t.Fatalf("live: %v", err)
	}
	if _, _, err := notify.NewProviders("bogus"); err == nil {
		t.Fatal("bogus must error")
	}
}

func TestNTF01_DiscountLineOnlyWhenPositive(t *testing.T) {
	e := newEnv()
	_ = e.n.SendOrderCreated(context.Background(), sample("id"))
	d := sample("id")
	d.Discount = 0
	_ = e.n.SendOrderCreated(context.Background(), d)
	g := e.m.Sent()
	if !strings.Contains(g[0].TextBody, "Diskon: -Rp 10.000") || !strings.Contains(g[0].HTMLBody, "Diskon: -Rp 10.000") {
		t.Errorf("discount missing: %s", g[0].TextBody)
	}
	if strings.Contains(g[1].TextBody, "Diskon") || strings.Contains(g[1].HTMLBody, "Diskon") {
		t.Errorf("zero discount shown")
	}
}
