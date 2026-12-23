package notify_test

import (
	"context"
	"strings"
	"testing"

	"smallroastery/internal/notify"
)

type sendFn func(*notify.Notifier, context.Context, notify.OrderEmailData) error

func render(t *testing.T, send sendFn, d notify.OrderEmailData) notify.Message {
	t.Helper()
	e := newEnv()
	if err := send(e.n, context.Background(), d); err != nil {
		t.Fatal(err)
	}
	return e.m.Sent()[0]
}

func created(n *notify.Notifier, ctx context.Context, d notify.OrderEmailData) error {
	return n.SendOrderCreated(ctx, d)
}

func nfr08Sample(lang string) notify.OrderEmailData {
	d := sample(lang)
	d.Items[0].WeightG = 250
	return d
}

func TestNFR08_ItemBlock_Literal(t *testing.T) {
	cases := []struct{ lang, text string }{
		{"id", "- Gayo Natural 250g x2 @ Rp 60.000 = Rp 120.000\n  Berat bersih: 250 g\n\n" +
			"Penyimpanan: Simpan dalam wadah tertutup di tempat sejuk dan kering, jauh dari sinar matahari langsung.\n\nSubtotal: Rp 120.000\n"},
		{"en", "- Gayo Natural 250g x2 @ Rp 60,000 = Rp 120,000\n  Net weight: 250 g\n\n" +
			"Storage: Store in a sealed container in a cool, dry place, away from direct sunlight.\n\nSubtotal: Rp 120,000\n"},
	}
	for _, c := range cases {
		t.Run("[NFR-08] text "+c.lang, func(t *testing.T) {
			m := render(t, created, nfr08Sample(c.lang))
			if !strings.Contains(m.TextBody, c.text) {
				t.Errorf("missing literal block:\n%s\n--- got:\n%s", c.text, m.TextBody)
			}
		})
	}
	t.Run("[NFR-08] html id", func(t *testing.T) {
		m := render(t, created, nfr08Sample("id"))
		for _, w := range []string{"Berat bersih: 250 g", "Penyimpanan: Simpan dalam wadah tertutup di tempat sejuk dan kering, jauh dari sinar matahari langsung."} {
			if !strings.Contains(m.HTMLBody, w) {
				t.Errorf("html missing %q:\n%s", w, m.HTMLBody)
			}
		}
	})
	t.Run("[NFR-08] html en", func(t *testing.T) {
		m := render(t, created, nfr08Sample("en"))
		for _, w := range []string{"Net weight: 250 g", "Storage: Store in a sealed container in a cool, dry place, away from direct sunlight."} {
			if !strings.Contains(m.HTMLBody, w) {
				t.Errorf("html missing %q:\n%s", w, m.HTMLBody)
			}
		}
	})
}

func TestNFR08_PIRT(t *testing.T) {
	for _, lang := range []string{"id", "en"} {
		t.Run("[NFR-08] empty PIRT prints no line "+lang, func(t *testing.T) {
			m := render(t, created, nfr08Sample(lang))
			if strings.Contains(m.TextBody, "PIRT") || strings.Contains(m.HTMLBody, "PIRT") {
				t.Errorf("PIRT leaked while empty:\n%s", m.TextBody)
			}
		})
	}
	t.Run("[NFR-08] id literal", func(t *testing.T) {
		d := nfr08Sample("id")
		d.PirtNumber = "P-IRT 2093374010001-27"
		m := render(t, created, d)
		want := "jauh dari sinar matahari langsung.\nPIRT / izin edar: P-IRT 2093374010001-27\n\nSubtotal"
		if !strings.Contains(m.TextBody, want) || !strings.Contains(m.HTMLBody, "PIRT / izin edar: P-IRT 2093374010001-27") {
			t.Errorf("text:\n%s\nhtml:\n%s", m.TextBody, m.HTMLBody)
		}
	})
	t.Run("[NFR-08] en literal and html escaping", func(t *testing.T) {
		d := nfr08Sample("en")
		d.PirtNumber = "<b>1</b>"
		m := render(t, created, d)
		if !strings.Contains(m.TextBody, "PIRT / distribution permit no.: <b>1</b>\n") {
			t.Errorf("text:\n%s", m.TextBody)
		}
		if strings.Contains(m.HTMLBody, "<b>1</b>") || !strings.Contains(m.HTMLBody, "&lt;b&gt;1&lt;/b&gt;") {
			t.Errorf("html not escaped:\n%s", m.HTMLBody)
		}
	})
	t.Run("[NFR-08] whitespace-only PIRT counts as empty", func(t *testing.T) {
		d := nfr08Sample("id")
		d.PirtNumber = "   "
		m := render(t, created, d)
		if strings.Contains(m.TextBody, "PIRT") {
			t.Errorf("blank PIRT printed:\n%s", m.TextBody)
		}
	})
}

func TestNFR08_NoRoastDateInAnyMail(t *testing.T) {
	sends := map[string]sendFn{
		"created": created,
		"paid": func(n *notify.Notifier, c context.Context, d notify.OrderEmailData) error {
			return n.SendPaymentReceived(c, d)
		},
		"shipped": func(n *notify.Notifier, c context.Context, d notify.OrderEmailData) error { return n.SendShipped(c, d) },
	}
	for name, send := range sends {
		for lang, word := range map[string]string{"id": "Disangrai", "en": "Roasted"} {
			t.Run("[NFR-08][CAT-09] "+name+" "+lang, func(t *testing.T) {
				m := render(t, send, nfr08Sample(lang))
				if strings.Contains(m.TextBody, word) || strings.Contains(m.HTMLBody, word) {
					t.Errorf("roast line in the buyer's mail:\n%s", m.TextBody)
				}
			})
		}
	}
}

func TestNFR08_WeightAndKinds(t *testing.T) {
	t.Run("[NFR-08] unknown weight prints no weight line", func(t *testing.T) {
		d := nfr08Sample("id")
		d.Items[0].WeightG = 0
		m := render(t, created, d)
		if strings.Contains(m.TextBody, "Berat bersih") {
			t.Errorf("weight line without weight:\n%s", m.TextBody)
		}
	})
	t.Run("[NFR-08] paid and shipped mails carry the block", func(t *testing.T) {
		d := nfr08Sample("id")
		d.PirtNumber = "P-IRT 1"
		for name, send := range map[string]sendFn{
			"paid": func(n *notify.Notifier, c context.Context, d notify.OrderEmailData) error {
				return n.SendPaymentReceived(c, d)
			},
			"shipped": func(n *notify.Notifier, c context.Context, d notify.OrderEmailData) error { return n.SendShipped(c, d) },
		} {
			m := render(t, send, d)
			for _, w := range []string{"Berat bersih: 250 g", "Penyimpanan: ", "PIRT / izin edar: P-IRT 1"} {
				if !strings.Contains(m.TextBody, w) {
					t.Errorf("%s missing %q:\n%s", name, w, m.TextBody)
				}
			}
		}
	})
	t.Run("[NFR-08] expired mail keeps the weight but no storage/PIRT", func(t *testing.T) {
		d := nfr08Sample("id")
		d.PirtNumber = "P-IRT 1"
		m := render(t, func(n *notify.Notifier, c context.Context, d notify.OrderEmailData) error { return n.SendExpired(c, d) }, d)
		if !strings.Contains(m.TextBody, "Berat bersih: 250 g") {
			t.Errorf("weight missing:\n%s", m.TextBody)
		}
		for _, w := range []string{"Penyimpanan", "PIRT"} {
			if strings.Contains(m.TextBody, w) {
				t.Errorf("expired mail contains %q:\n%s", w, m.TextBody)
			}
		}
	})
}
