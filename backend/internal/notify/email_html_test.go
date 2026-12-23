package notify_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"smallroastery/internal/notify"
)

func TestNTF01_HTMLCarriesTheShopIdentity(t *testing.T) {
	sends := map[string]sendFn{
		"created": created,
		"paid": func(n *notify.Notifier, c context.Context, d notify.OrderEmailData) error {
			return n.SendPaymentReceived(c, d)
		},
		"shipped": func(n *notify.Notifier, c context.Context, d notify.OrderEmailData) error { return n.SendShipped(c, d) },
		"expired": func(n *notify.Notifier, c context.Context, d notify.OrderEmailData) error { return n.SendExpired(c, d) },
	}
	external := regexp.MustCompile(`<img|<link|<script|@import|url\(`)
	for kind, send := range sends {
		t.Run("[NTF-01] "+kind, func(t *testing.T) {
			h := render(t, send, sample("id")).HTMLBody
			// Palette and wordmark of the storefront (frontend/app/globals.css, lib/site.ts).
			for _, want := range []string{`<html lang="id"`, "Small Roastery", "#faf6ef", "#2a1d16", "Georgia", "SR-0042"} {
				if !strings.Contains(h, want) {
					t.Errorf("html missing %q", want)
				}
			}
			if m := external.FindString(h); m != "" {
				t.Errorf("html loads something external or blockable: %q", m)
			}
			has := func(s string) bool { return strings.Contains(h, s) }
			if has("1234567890") != (kind == "created") {
				t.Errorf("bank account shown = %v", has("1234567890"))
			}
			if has("RESI999") != (kind == "shipped") {
				t.Errorf("tracking number shown = %v", has("RESI999"))
			}
			if has(`href="https://shop.example/track/abc"`) != (kind != "expired") {
				t.Errorf("tracking button shown = %v", has(`href="https://shop.example/track/abc"`))
			}
		})
	}
}
