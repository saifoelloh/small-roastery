package main

import (
	"strings"
	"testing"
)

func TestShippingProviderFromMode(t *testing.T) { // SHP-01
	t.Run("[SHP-01] empty and fake select the fake provider", func(t *testing.T) {
		for _, mode := range []string{"", "fake"} {
			p, err := shippingProvider(mode)
			if err != nil || p == nil {
				t.Fatalf("mode %q: %v %v", mode, p, err)
			}
		}
	})
	t.Run("[SHP-01] live fails at start with a message that names the mode and the task", func(t *testing.T) {
		p, err := shippingProvider("live")
		if err == nil || p != nil || !strings.Contains(err.Error(), "PROVIDER_MODE=live") || !strings.Contains(err.Error(), "LIVE-01") {
			t.Fatalf("live: %v %v", p, err)
		}
	})
	t.Run("[SHP-01] an unknown mode is rejected, not treated as fake", func(t *testing.T) {
		if _, err := shippingProvider("sandbox"); err == nil || !strings.Contains(err.Error(), "sandbox") {
			t.Fatalf("err = %v", err)
		}
		if _, err := shippingProvider("FAKE"); err == nil {
			t.Fatal("mode matching is case-sensitive")
		}
	})
}

func TestProviderMode_NFR04(t *testing.T) {
	for _, tc := range []struct {
		env, want string
		errHas    string
	}{
		{"", "fake", ""},
		{"fake", "fake", ""},
		{"live", "", "live mode is not enabled"},
		{"bogus", "", `unknown PROVIDER_MODE "bogus"`},
	} {
		t.Run("["+tc.env+"]", func(t *testing.T) {
			t.Setenv("PROVIDER_MODE", tc.env)
			got, err := providerMode()
			if tc.errHas == "" {
				if err != nil || got != tc.want {
					t.Fatalf("got %q err %v", got, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.errHas) {
				t.Fatalf("err = %v, want containing %q", err, tc.errHas)
			}
		})
	}
}

func TestDevRoutes_NFR04(t *testing.T) {
	for env, want := range map[string]bool{"": false, "1": true, "true": false, "0": false} {
		t.Setenv("DEV_ROUTES", env)
		if got := devRoutesEnabled(); got != want {
			t.Errorf("DEV_ROUTES=%q -> %v, want %v", env, got, want)
		}
	}
}
