package httpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"smallroastery/internal/clock"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/notify"
)

func do(h http.Handler, method, path, remote string, hdr map[string]string) *httptest.ResponseRecorder {
	if path == "/api/orders" && method == http.MethodPost {
		// the generated wrapper rejects requests without a valid key before the guard runs
		hdr = map[string]string{"Idempotency-Key": "0123456789abcdef", "X-Forwarded-For": hdr["X-Forwarded-For"]}
	}
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	r.RemoteAddr = remote
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestSecurityHeaders_NFR04(t *testing.T) {
	h := httpserver.New(httpserver.Deps{})
	for _, p := range []string{"/api/health", "/api/nope"} {
		rec := do(h, http.MethodGet, p, "1.1.1.1:1", nil)
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s nosniff = %q", p, got)
		}
		if got := rec.Header().Get("Referrer-Policy"); got != "no-referrer" {
			t.Errorf("%s referrer = %q", p, got)
		}
		csp := rec.Header().Get("Content-Security-Policy")
		if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s csp = %q", p, csp)
		}
	}
	// error responses from the guard carry them too
	rec := do(h, http.MethodGet, "/api/admin/me", "1.1.1.1:1", nil)
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("401 response lacks nosniff (status %d)", rec.Code)
	}
}

func TestOrderRateLimit_CHK08(t *testing.T) {
	start := time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)
	cfg := httpserver.OrderLimitsConfig{
		Order:  httpserver.LimitRule{Limit: 2, Window: time.Hour},
		Lookup: httpserver.LimitRule{Limit: 3, Window: time.Hour},
		Claim:  httpserver.LimitRule{Limit: 4, Window: time.Hour},
	}
	newH := func(clk clock.Clock, trust bool) http.Handler {
		return httpserver.New(httpserver.Deps{OrderLimits: httpserver.NewOrderLimits(clk, cfg), TrustProxy: trust})
	}
	const claim = "/api/orders/track/tok/claim-payment"
	routes := []struct {
		name, path string
		limit      int
	}{{"order", "/api/orders", 2}, {"lookup", "/api/orders/lookup", 3}, {"claim", claim, 4}}

	for _, rt := range routes {
		t.Run(rt.name+" is blocked after its limit with 429 + Retry-After", func(t *testing.T) {
			h := newH(clock.NewFake(start), false)
			for i := range rt.limit {
				if rec := do(h, http.MethodPost, rt.path, "9.9.9.9:1", nil); rec.Code == http.StatusTooManyRequests {
					t.Fatalf("request %d limited too early", i+1)
				}
			}
			rec := do(h, http.MethodPost, rt.path, "9.9.9.9:1", nil)
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("status = %d, want 429", rec.Code)
			}
			if rec.Header().Get("Retry-After") == "" {
				t.Error("no Retry-After")
			}
			var body struct{ Code string }
			if json.Unmarshal(rec.Body.Bytes(), &body) != nil || body.Code != "rate_limited" {
				t.Errorf("body = %s", rec.Body.String())
			}
			if rec := do(h, http.MethodPost, rt.path, "8.8.8.8:1", nil); rec.Code == http.StatusTooManyRequests {
				t.Error("another IP shares the budget")
			}
		})
	}

	t.Run("budgets are per route", func(t *testing.T) {
		h := newH(clock.NewFake(start), false)
		for range 3 {
			do(h, http.MethodPost, "/api/orders", "9.9.9.9:1", nil)
		}
		if rec := do(h, http.MethodPost, "/api/orders/lookup", "9.9.9.9:1", nil); rec.Code == http.StatusTooManyRequests {
			t.Fatal("order budget leaked into lookup")
		}
	})
	t.Run("window expiry restores the budget", func(t *testing.T) {
		clk := clock.NewFake(start)
		h := newH(clk, false)
		for range 3 {
			do(h, http.MethodPost, "/api/orders", "9.9.9.9:1", nil)
		}
		clk.Advance(time.Hour + time.Second)
		if rec := do(h, http.MethodPost, "/api/orders", "9.9.9.9:1", nil); rec.Code == http.StatusTooManyRequests {
			t.Fatal("still limited after the window")
		}
	})
	t.Run("claim undo and track reads are not limited", func(t *testing.T) {
		h := newH(clock.NewFake(start), false)
		for range 20 {
			if rec := do(h, http.MethodPost, claim+"/undo", "9.9.9.9:1", nil); rec.Code == http.StatusTooManyRequests {
				t.Fatal("undo limited")
			}
			if rec := do(h, http.MethodGet, "/api/orders/track/tok", "9.9.9.9:1", nil); rec.Code == http.StatusTooManyRequests {
				t.Fatal("track read limited")
			}
		}
	})
	t.Run("trusted proxy uses the forwarded address", func(t *testing.T) {
		h := newH(clock.NewFake(start), true)
		for range 3 {
			do(h, http.MethodPost, "/api/orders", "10.0.0.1:1", map[string]string{"X-Forwarded-For": "5.5.5.5"})
		}
		if rec := do(h, http.MethodPost, "/api/orders", "10.0.0.1:1", map[string]string{"X-Forwarded-For": "5.5.5.5"}); rec.Code != http.StatusTooManyRequests {
			t.Fatal("same forwarded client not limited")
		}
		if rec := do(h, http.MethodPost, "/api/orders", "10.0.0.1:1", map[string]string{"X-Forwarded-For": "6.6.6.6"}); rec.Code == http.StatusTooManyRequests {
			t.Fatal("different forwarded client limited")
		}
	})
	t.Run("defaults: 10 orders, 20 lookups, 30 claims per hour per IP", func(t *testing.T) {
		d := httpserver.DefaultOrderLimits()
		if d.Order != (httpserver.LimitRule{Limit: 10, Window: time.Hour}) ||
			d.Lookup != (httpserver.LimitRule{Limit: 20, Window: time.Hour}) ||
			d.Claim != (httpserver.LimitRule{Limit: 30, Window: time.Hour}) {
			t.Fatalf("defaults = %+v", d)
		}
	})
	t.Run("no limiter configured means no limit", func(t *testing.T) {
		h := httpserver.New(httpserver.Deps{})
		for range 50 {
			if rec := do(h, http.MethodPost, "/api/orders", "9.9.9.9:1", nil); rec.Code == http.StatusTooManyRequests {
				t.Fatal("limited without a limiter")
			}
		}
	})
}

func TestDevOutbox_NTF05(t *testing.T) {
	list := func(context.Context, int) ([]notify.OutboxEntry, error) {
		return []notify.OutboxEntry{
			{ID: 2, Kind: notify.KindAlertNewOrder, Ref: "SR-2", Status: notify.StatusSent, Attempts: 1, Alert: &notify.Alert{Kind: notify.KindAlertNewOrder, Ref: "SR-2", Text: "Pesanan baru"}},
			{ID: 1, Kind: notify.KindOrderCreated, Ref: "SR-1", Status: notify.StatusFailed, Error: "smtp down", Attempts: 2,
				Message: &notify.Message{To: "budi@example.com", Subject: "Pesanan <SR-1>", TextBody: "halo", HTMLBody: "<p>x</p>"}},
		}, nil
	}
	mk := func(mode string, dev bool, l func(context.Context, int) ([]notify.OutboxEntry, error)) http.Handler {
		return httpserver.New(httpserver.Deps{ProviderMode: mode, DevRoutes: dev, OutboxList: l})
	}

	t.Run("fake mode + DEV_ROUTES serves JSON newest first", func(t *testing.T) {
		rec := do(mk("fake", true, list), http.MethodGet, "/dev/outbox.json", "1.1.1.1:1", nil)
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("status %d ct %q", rec.Code, rec.Header().Get("Content-Type"))
		}
		var out []struct {
			ID      int64
			Kind    string
			Ref     string
			Status  string
			Error   string
			To      string
			Subject string
			Body    string
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out) != 2 {
			t.Fatalf("body %s err %v", rec.Body.String(), err)
		}
		if out[0].ID != 2 || out[1].To != "budi@example.com" || out[1].Status != "FAILED" || out[1].Error != "smtp down" || out[1].Body != "halo" || out[0].Body != "Pesanan baru" {
			t.Fatalf("out = %+v", out)
		}
	})
	t.Run("HTML page is readable and escapes content", func(t *testing.T) {
		rec := do(mk("fake", true, list), http.MethodGet, "/dev/outbox", "1.1.1.1:1", nil)
		body := rec.Body.String()
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("status %d ct %q", rec.Code, rec.Header().Get("Content-Type"))
		}
		for _, want := range []string{"SR-1", "budi@example.com", "smtp down", "FAILED", "SENT", "Pesanan &lt;SR-1&gt;"} {
			if !strings.Contains(body, want) {
				t.Errorf("page lacks %q", want)
			}
		}
		if strings.Contains(body, "Pesanan <SR-1>") {
			t.Error("subject not escaped")
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Error("security headers missing on dev page")
		}
	})
	t.Run("404 unless fake mode AND DEV_ROUTES", func(t *testing.T) {
		cases := []struct {
			name string
			h    http.Handler
		}{
			{"fake without DEV_ROUTES", mk("fake", false, list)},
			{"live with DEV_ROUTES", mk("live", true, list)},
			{"empty mode with DEV_ROUTES", mk("", true, list)},
			{"fake + DEV_ROUTES but no store", mk("fake", true, nil)},
		}
		for _, c := range cases {
			for _, p := range []string{"/dev/outbox", "/dev/outbox.json"} {
				rec := do(c.h, http.MethodGet, p, "1.1.1.1:1", nil)
				if rec.Code != http.StatusNotFound {
					t.Errorf("%s %s: status %d", c.name, p, rec.Code)
				}
				if strings.Contains(rec.Body.String(), "budi@example.com") {
					t.Errorf("%s %s leaks outbox content", c.name, p)
				}
			}
		}
	})
	t.Run("store failure gives 500 without details", func(t *testing.T) {
		bad := func(context.Context, int) ([]notify.OutboxEntry, error) { return nil, context.DeadlineExceeded }
		rec := do(mk("fake", true, bad), http.MethodGet, "/dev/outbox.json", "1.1.1.1:1", nil)
		if rec.Code != 500 || strings.Contains(rec.Body.String(), "deadline") {
			t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
		}
	})
}
