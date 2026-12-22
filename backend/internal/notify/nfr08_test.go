package notify_test

import (
	"context"
	"strings"
	"testing"
	"time"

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
		{"id", "- Gayo Natural 250g x2 @ Rp 60.000 = Rp 120.000\n  Berat bersih: 250 g\n  Disangrai: 18 Des 2026\n\n" +
			"Penyimpanan: Simpan dalam wadah tertutup di tempat sejuk dan kering, jauh dari sinar matahari langsung.\n\nSubtotal: Rp 120.000\n"},
		{"en", "- Gayo Natural 250g x2 @ Rp 60,000 = Rp 120,000\n  Net weight: 250 g\n  Roasted: Dec 18, 2026\n\n" +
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
		for _, w := range []string{"Berat bersih: 250 g", "Disangrai: 18 Des 2026", "Penyimpanan: Simpan dalam wadah tertutup di tempat sejuk dan kering, jauh dari sinar matahari langsung."} {
			if !strings.Contains(m.HTMLBody, w) {
				t.Errorf("html missing %q:\n%s", w, m.HTMLBody)
			}
		}
	})
	t.Run("[NFR-08] html en", func(t *testing.T) {
		m := render(t, created, nfr08Sample("en"))
		for _, w := range []string{"Net weight: 250 g", "Roasted: Dec 18, 2026", "Storage: Store in a sealed container in a cool, dry place, away from direct sunlight."} {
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

func TestNFR08_UnknownRoastDate(t *testing.T) {
	for lang, want := range map[string]string{"id": "  Disangrai: dibuat saat dipanggang\n", "en": "  Roasted: made when roasted\n"} {
		t.Run("[NFR-08] nil roast date "+lang, func(t *testing.T) {
			d := nfr08Sample(lang)
			d.Items[0].RoastDate = nil
			m := render(t, created, d)
			if !strings.Contains(m.TextBody, want) || !strings.Contains(m.HTMLBody, strings.TrimSpace(want)) {
				t.Errorf("want %q:\n%s", want, m.TextBody)
			}
			if strings.Contains(m.TextBody, "0001") || strings.Contains(m.TextBody, "Jan 1,") || strings.Contains(m.TextBody, "1 Jan") {
				t.Errorf("zero date printed:\n%s", m.TextBody)
			}
		})
	}
	t.Run("[NFR-08] a known date never shows the pending wording", func(t *testing.T) {
		m := render(t, created, nfr08Sample("id"))
		if strings.Contains(m.TextBody, "dibuat saat dipanggang") {
			t.Errorf("pending wording with a date:\n%s", m.TextBody)
		}
	})
	t.Run("[NFR-08] roast date is shown in Asia/Jakarta", func(t *testing.T) {
		d := nfr08Sample("id")
		late := time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC) // 19 Dec 01:00 WIB
		d.Items[0].RoastDate = &late
		if m := render(t, created, d); !strings.Contains(m.TextBody, "Disangrai: 19 Des 2026\n") {
			t.Errorf("not WIB:\n%s", m.TextBody)
		}
	})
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
			for _, w := range []string{"Berat bersih: 250 g", "Disangrai: 18 Des 2026", "Penyimpanan: ", "PIRT / izin edar: P-IRT 1"} {
				if !strings.Contains(m.TextBody, w) {
					t.Errorf("%s missing %q:\n%s", name, w, m.TextBody)
				}
			}
		}
	})
	t.Run("[NFR-08] expired mail keeps the weight but no roast/storage/PIRT", func(t *testing.T) {
		d := nfr08Sample("id")
		d.PirtNumber = "P-IRT 1"
		m := render(t, func(n *notify.Notifier, c context.Context, d notify.OrderEmailData) error { return n.SendExpired(c, d) }, d)
		if !strings.Contains(m.TextBody, "Berat bersih: 250 g") {
			t.Errorf("weight missing:\n%s", m.TextBody)
		}
		for _, w := range []string{"Disangrai", "Penyimpanan", "PIRT"} {
			if strings.Contains(m.TextBody, w) {
				t.Errorf("expired mail contains %q:\n%s", w, m.TextBody)
			}
		}
	})
}

func TestNFR08_EarliestRoastDate(t *testing.T) {
	d := func(day int) *time.Time { x := time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC); return &x }
	if got := notify.EarliestRoastDate(nil); got != nil {
		t.Errorf("no allocations = %v, want nil", got)
	}
	if got := notify.EarliestRoastDate([]*time.Time{d(20), d(18), d(19)}); got == nil || got.Day() != 18 {
		t.Errorf("earliest = %v, want 18", got)
	}
	if got := notify.EarliestRoastDate([]*time.Time{d(20), nil}); got != nil {
		t.Errorf("one unknown batch = %v, want nil (unknown wins)", got)
	}
}
