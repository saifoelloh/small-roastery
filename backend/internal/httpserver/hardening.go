package httpserver

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"

	"smallroastery/internal/clock"
	"smallroastery/internal/ratelimit"
)

// withSecurityHeaders suits a JSON API: nothing may be loaded or framed from its responses.
func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		next.ServeHTTP(w, r)
	})
}

// LimitRule allows Limit requests per Window per client IP.
type LimitRule struct {
	Limit  int
	Window time.Duration
}

type OrderLimitsConfig struct {
	Order, Lookup, Claim LimitRule
	Voucher              LimitRule // zero Limit leaves the route unguarded
}

// DefaultOrderLimits: 10 orders, 20 lookups, 30 payment claims and 60 voucher previews per hour per IP (CHK-08).
func DefaultOrderLimits() OrderLimitsConfig {
	return OrderLimitsConfig{
		Order:   LimitRule{Limit: 10, Window: time.Hour},
		Lookup:  LimitRule{Limit: 20, Window: time.Hour},
		Claim:   LimitRule{Limit: 30, Window: time.Hour},
		Voucher: LimitRule{Limit: 60, Window: time.Hour},
	}
}

// OrderLimits holds one limiter per guarded public route.
type OrderLimits struct {
	byPattern map[string]*ratelimit.Limiter
	window    map[string]time.Duration
}

func NewOrderLimits(clk clock.Clock, cfg OrderLimitsConfig) *OrderLimits {
	rules := map[string]LimitRule{
		"POST /api/orders":                             cfg.Order,
		"POST /api/orders/lookup":                      cfg.Lookup,
		"POST /api/orders/track/{token}/claim-payment": cfg.Claim,
		"POST /api/vouchers/validate":                  cfg.Voucher,
	}
	l := &OrderLimits{byPattern: map[string]*ratelimit.Limiter{}, window: map[string]time.Duration{}}
	for p, r := range rules {
		if r.Limit <= 0 {
			continue
		}
		l.byPattern[p] = ratelimit.New(clk, r.Limit, r.Window)
		l.window[p] = r.Window
	}
	return l
}

// allow reports whether the request is within budget; unguarded patterns always pass.
func (l *OrderLimits) allow(pattern, ip string) (ok bool, retryAfter time.Duration) {
	lim, guarded := l.byPattern[pattern]
	if !guarded || lim.Allow(ip) {
		return true, 0
	}
	return false, l.window[pattern]
}

func writeRateLimited(w http.ResponseWriter, retryAfter time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
	writeError(w, http.StatusTooManyRequests, "rate_limited", "too many requests, try again later")
}

const devOutboxLimit = 200

func (s *server) devEnabled() bool {
	return s.deps.ProviderMode == "fake" && s.deps.DevRoutes && s.deps.OutboxList != nil
}

type devOutboxItem struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Ref      string `json:"ref"`
	Status   string `json:"status"`
	Attempts int    `json:"attempts"`
	Error    string `json:"error"`
	To       string `json:"to"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
}

func (s *server) devOutboxItems(w http.ResponseWriter, r *http.Request) ([]devOutboxItem, bool) {
	if !s.devEnabled() {
		http.NotFound(w, r)
		return nil, false
	}
	entries, err := s.deps.OutboxList(r.Context(), devOutboxLimit)
	if err != nil {
		handleError(w, r, fmt.Errorf("dev outbox: %w", err))
		return nil, false
	}
	items := make([]devOutboxItem, 0, len(entries))
	for _, e := range entries {
		it := devOutboxItem{ID: e.ID, Kind: e.Kind, Ref: e.Ref, Status: e.Status, Attempts: e.Attempts, Error: e.Error}
		switch {
		case e.Message != nil:
			it.To, it.Subject, it.Body = e.Message.To, e.Message.Subject, e.Message.TextBody
		case e.Alert != nil:
			it.Body = e.Alert.Text
		}
		items = append(items, it)
	}
	return items, true
}

func (s *server) devOutboxJSON(w http.ResponseWriter, r *http.Request) {
	items, ok := s.devOutboxItems(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

func (s *server) devOutboxHTML(w http.ResponseWriter, r *http.Request) {
	items, ok := s.devOutboxItems(w, r)
	if !ok {
		return
	}
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="en"><meta charset="utf-8"><title>Dev outbox</title>
<style>body{font:15px/1.5 system-ui,sans-serif;max-width:60rem;margin:2rem auto;padding:0 1rem}
article{border-top:1px solid #999;padding:.75rem 0}.FAILED{color:#b00020}pre{white-space:pre-wrap;background:#f4f4f4;padding:.5rem}</style>
<h1>Dev outbox</h1><p>Fake provider mode only. Newest first.</p>`)
	if len(items) == 0 {
		b.WriteString("<p>Empty.</p>")
	}
	for _, it := range items {
		fmt.Fprintf(&b, `<article><h2>#%d %s <small>%s</small></h2><p><strong class="%s">%s</strong>, attempts: %d`,
			it.ID, html.EscapeString(it.Kind), html.EscapeString(it.Ref), html.EscapeString(it.Status), html.EscapeString(it.Status), it.Attempts)
		if it.Error != "" {
			fmt.Fprintf(&b, ", error: %s", html.EscapeString(it.Error))
		}
		b.WriteString("</p>")
		if it.To != "" {
			fmt.Fprintf(&b, "<p>To: %s<br>Subject: %s</p>", html.EscapeString(it.To), html.EscapeString(it.Subject))
		}
		fmt.Fprintf(&b, "<pre>%s</pre></article>", html.EscapeString(it.Body))
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	_, _ = w.Write([]byte(b.String()))
}
