package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	req := func(remote, xff string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = remote
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		return r
	}

	t.Run("[ADM-01] without a trusted proxy the socket address is used and X-Forwarded-For is ignored", func(t *testing.T) {
		if got := clientIP(req("203.0.113.5:4444", "1.2.3.4"), false); got != "203.0.113.5" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("[ADM-01] behind a trusted proxy the entry appended by the proxy (rightmost) is used", func(t *testing.T) {
		if got := clientIP(req("172.18.0.2:5555", "6.6.6.6, 203.0.113.9"), true); got != "203.0.113.9" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("[ADM-01] trusted proxy without the header falls back to the socket address", func(t *testing.T) {
		if got := clientIP(req("172.18.0.2:5555", ""), true); got != "172.18.0.2" {
			t.Fatalf("got %q", got)
		}
	})
}
