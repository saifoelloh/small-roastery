package httpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/auth"
	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
	"smallroastery/internal/testutil"
)

// recorder wraps a provider and remembers the rate inputs it saw.
type recorder struct {
	shipping.Provider
	mu  sync.Mutex
	got []shipping.RateInput
}

func (r *recorder) GetRates(ctx context.Context, in shipping.RateInput) ([]shipping.Rate, error) {
	r.mu.Lock()
	r.got = append(r.got, in)
	r.mu.Unlock()
	return r.Provider.GetRates(ctx, in)
}

func (r *recorder) calls() []shipping.RateInput {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]shipping.RateInput(nil), r.got...)
}

type senv struct {
	env
	pool *pgxpool.Pool
	cat  *catalog.Service
	set  *settings.Service
	clk  *clock.Fake
	rec  *recorder
	cap  *bool

	login_ *loginCache
}

type loginCache struct {
	once sync.Once
	c    *http.Cookie
	csrf string
}

type sopts struct {
	provider shipping.Provider
}

// newSEnv builds a server with settings, catalog, a fake shipping provider and a controllable clock.
func newSEnv(t *testing.T, o sopts) senv {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	// Monday 2026-12-21 10:00 Jakarta.
	clk := clock.NewFake(time.Date(2026, 12, 21, 3, 0, 0, 0, time.UTC))
	svc := auth.NewService(pool, clk)
	pw, err := svc.CreateAdmin(t.Context(), "owner@roastery.id")
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.NewService(pool, clk, catalog.NoStock{})
	set := settings.NewService(pool, clk)
	prov := o.provider
	if prov == nil {
		f, err := shipping.NewFakeProvider()
		if err != nil {
			t.Fatal(err)
		}
		prov = f
	}
	rec := &recorder{Provider: prov}
	full := false
	h := httpserver.New(httpserver.Deps{
		Auth: svc, Catalog: cat, Settings: set, ShippingProvider: rec, RateCache: shipping.NewMemoryCache(clk), Clock: clk,
		DailyCapFull: func(context.Context) (bool, error) { return full, nil },
	})
	return senv{env: env{h: h, password: pw}, pool: pool, cat: cat, set: set, clk: clk, rec: rec, cap: &full, login_: &loginCache{}}
}

func (e senv) put(t *testing.T, body string) *httptest.ResponseRecorder {
	t.Helper()
	c, csrf := e.session(t)
	return e.do("PUT", "/api/admin/settings", body, map[string]string{"X-CSRF-Token": csrf}, c)
}

// session logs in once per environment; repeated logins would trip the login rate limit.
func (e senv) session(t *testing.T) (*http.Cookie, string) {
	t.Helper()
	e.login_.once.Do(func() { e.login_.c, e.login_.csrf = e.login(t) })
	return e.login_.c, e.login_.csrf
}

func (e senv) adminGet(t *testing.T) map[string]any {
	t.Helper()
	c, _ := e.session(t)
	rec := e.do("GET", "/api/admin/settings", "", nil, c)
	if rec.Code != 200 {
		t.Fatalf("GET settings = %d %s", rec.Code, rec.Body)
	}
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAdminSettingsAuth(t *testing.T) { // ADM-05, ADM-01
	e := newSEnv(t, sopts{})
	t.Run("[ADM-05] GET without a session is 401", func(t *testing.T) {
		if rec := e.do("GET", "/api/admin/settings", "", nil, nil); rec.Code != 401 {
			t.Fatalf("status %d", rec.Code)
		}
	})
	t.Run("[ADM-05] PUT without a session is 401", func(t *testing.T) {
		if rec := e.do("PUT", "/api/admin/settings", `{"daily_order_cap":5}`, nil, nil); rec.Code != 401 {
			t.Fatalf("status %d", rec.Code)
		}
	})
	t.Run("[ADM-05] PUT without the CSRF header is 403 and changes nothing", func(t *testing.T) {
		c, _ := e.login(t)
		rec := e.do("PUT", "/api/admin/settings", `{"daily_order_cap":5}`, nil, c)
		if rec.Code != 403 || errCode(t, rec) != "csrf_invalid" {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		if e.adminGet(t)["daily_order_cap"] != float64(20) {
			t.Fatal("setting changed without CSRF")
		}
	})
	t.Run("[ADM-05] PUT with a wrong CSRF token is 403", func(t *testing.T) {
		c, _ := e.login(t)
		rec := e.do("PUT", "/api/admin/settings", `{"daily_order_cap":5}`, map[string]string{"X-CSRF-Token": "nope"}, c)
		if rec.Code != 403 {
			t.Fatalf("status %d", rec.Code)
		}
	})
}

func TestAdminSettingsReadWrite(t *testing.T) { // ADM-05
	e := newSEnv(t, sopts{})
	t.Run("[ADM-05] GET returns every key with defaults applied", func(t *testing.T) {
		m := e.adminGet(t)
		for _, k := range []string{"bank_accounts", "origin", "packaging_tare_g", "box_dims", "payment_ttl_hours", "daily_order_cap", "shrink_default_pct",
			"rest_days", "store_open", "announcement", "flat_rate_fallback", "shipping_promise", "instant_rounding", "claim_extension_hours",
			"claim_undo_seconds", "order_prefix", "whatsapp_number", "pirt_number", "completed_after_days", "rate_cache_ttl_h", "unique_code_range"} {
			if _, ok := m[k]; !ok {
				t.Errorf("key %q missing", k)
			}
		}
		if m["daily_order_cap"] != float64(20) || m["order_prefix"] != "RST" || m["bank_accounts"] == nil {
			t.Fatalf("defaults wrong: %v", m)
		}
	})
	t.Run("[ADM-05] a valid PUT is applied, returned, and visible to the next GET", func(t *testing.T) {
		rec := e.put(t, `{"daily_order_cap":42,"whatsapp_number":"0812-3456-7890","bank_accounts":[{"bank":"BCA","account_number":"1234567890","account_name":"Saipul"}]}`)
		if rec.Code != 200 {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		var got map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if got["daily_order_cap"] != float64(42) || got["whatsapp_number"] != "+6281234567890" {
			t.Fatalf("response %v", got)
		}
		again := e.adminGet(t)
		if again["daily_order_cap"] != float64(42) || again["payment_ttl_hours"] != float64(24) {
			t.Fatalf("GET after PUT %v", again)
		}
	})
	t.Run("[ADM-05] the audit log records the admin's email", func(t *testing.T) {
		var actor string
		if err := e.pool.QueryRow(t.Context(), `SELECT actor FROM audit_logs ORDER BY id DESC LIMIT 1`).Scan(&actor); err != nil || actor != "owner@roastery.id" {
			t.Fatalf("actor %q err %v", actor, err)
		}
	})
}

func TestAdminSettingsRejects(t *testing.T) { // ADM-05
	e := newSEnv(t, sopts{})
	if rec := e.put(t, `{"daily_order_cap":30}`); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	bad := map[string]string{
		"out of range":            `{"daily_order_cap":0}`,
		"negative tare":           `{"packaging_tare_g":-1}`,
		"valid plus invalid":      `{"rest_days":5,"packaging_tare_g":-1}`,
		"unknown key":             `{"nope":1}`,
		"unknown nested key":      `{"origin":{"area_id":"a","address":"b","x":1}}`,
		"null value":              `{"store_open":null}`,
		"wrong type":              `{"daily_order_cap":"ten"}`,
		"bad prefix":              `{"order_prefix":"rst"}`,
		"bad hours":               `{"shipping_promise":{"instant":{"window_start":"25:00","window_end":"26:00","ship_days":[1]},"regular":{"cutoff":"15:00","ship_days":[1]}}}`,
		"six bank accounts":       `{"bank_accounts":[` + strings.Repeat(`{"bank":"B","account_number":"12345","account_name":"N"},`, 5) + `{"bank":"B","account_number":"12345","account_name":"N"}]}`,
		"malformed json":          `{"daily_order_cap":`,
		"array instead of object": `[]`,
	}
	for name, body := range bad {
		t.Run("[ADM-05] "+name+" is 400 and nothing changes", func(t *testing.T) {
			rec := e.put(t, body)
			if rec.Code != 400 {
				t.Fatalf("status %d %s", rec.Code, rec.Body)
			}
			if c := errCode(t, rec); c != "validation" && c != "bad_request" {
				t.Fatalf("code %q", c)
			}
			m := e.adminGet(t)
			if m["daily_order_cap"] != float64(30) || m["rest_days"] != float64(0) || m["packaging_tare_g"] == float64(-1) {
				t.Fatalf("state changed: %v", m)
			}
		})
	}
}

func TestPublicStore(t *testing.T) { // NFR-07, ADM-05
	e := newSEnv(t, sopts{})
	if rec := e.put(t, `{"bank_accounts":[{"bank":"BCA","account_number":"9876543210","account_name":"Rahasia Pemilik"}],"whatsapp_number":"081234567890","pirt_number":"P-IRT 123","announcement":"Libur tanggal 25","packaging_tare_g":120,"store_open":false}`); rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	t.Run("[ADM-05] GET /api/store is public and never leaks bank accounts", func(t *testing.T) {
		rec := e.do("GET", "/api/store", "", nil, nil)
		if rec.Code != 200 {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		body := rec.Body.String()
		for _, secret := range []string{"bank_accounts", "9876543210", "Rahasia Pemilik", "BCA", "account_number"} {
			if strings.Contains(body, secret) {
				t.Fatalf("public store leaks %q: %s", secret, body)
			}
		}
	})
	t.Run("[NFR-07] it carries the WhatsApp number, PIRT, announcement, tare, and open flag", func(t *testing.T) {
		var m struct {
			StoreOpen       bool   `json:"store_open"`
			Announcement    string `json:"announcement"`
			Whatsapp        string `json:"whatsapp_number"`
			Pirt            string `json:"pirt_number"`
			Tare            int    `json:"packaging_tare_g"`
			DailyCapFull    bool   `json:"daily_cap_full"`
			ShippingPromise struct {
				Instant struct {
					WindowStart string `json:"window_start"`
					WindowEnd   string `json:"window_end"`
					ShipDays    []int  `json:"ship_days"`
					Text        string `json:"text"`
				} `json:"instant"`
				Regular struct {
					Cutoff string `json:"cutoff"`
					Text   string `json:"text"`
				} `json:"regular"`
			} `json:"shipping_promise"`
		}
		rec := e.do("GET", "/api/store", "", nil, nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
		if m.StoreOpen || m.Announcement != "Libur tanggal 25" || m.Whatsapp != "+6281234567890" || m.Pirt != "P-IRT 123" || m.Tare != 120 {
			t.Fatalf("store = %+v", m)
		}
		sp := m.ShippingPromise
		if sp.Instant.WindowStart != "08:00" || sp.Instant.WindowEnd != "14:00" || len(sp.Instant.ShipDays) != 6 || sp.Regular.Cutoff != "15:00" {
			t.Fatalf("promise = %+v", sp)
		}
		if !strings.Contains(sp.Instant.Text, "08:00") || !strings.Contains(sp.Instant.Text, "14:00") || !strings.Contains(sp.Regular.Text, "15:00") {
			t.Fatalf("promise text = %q / %q", sp.Instant.Text, sp.Regular.Text)
		}
	})
	t.Run("[CHK-10] it carries the primary unique-code range (default 101-999), follows settings, and hides the fallback range", func(t *testing.T) {
		get := func() (int, int, string) {
			rec := e.do("GET", "/api/store", "", nil, nil)
			var m struct {
				Range *struct {
					Min int `json:"min"`
					Max int `json:"max"`
				} `json:"unique_code_range"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
				t.Fatal(err)
			}
			if m.Range == nil {
				t.Fatalf("unique_code_range missing: %s", rec.Body)
			}
			return m.Range.Min, m.Range.Max, rec.Body.String()
		}
		if lo, hi, _ := get(); lo != 101 || hi != 999 {
			t.Fatalf("default range = %d-%d, want 101-999", lo, hi)
		}
		if rec := e.put(t, `{"unique_code_range":{"min":201,"max":899,"extended_min":1201,"extended_max":1899}}`); rec.Code != 200 {
			t.Fatal(rec.Body)
		}
		lo, hi, body := get()
		if lo != 201 || hi != 899 {
			t.Fatalf("range = %d-%d, want 201-899", lo, hi)
		}
		for _, hidden := range []string{"extended", "1201", "1899"} {
			if strings.Contains(body, hidden) {
				t.Fatalf("public store leaks the fallback range (%q): %s", hidden, body)
			}
		}
	})
	t.Run("[CAP-03] daily_cap_full follows the quota hook", func(t *testing.T) {
		get := func() bool {
			var m struct {
				Full bool `json:"daily_cap_full"`
			}
			_ = json.Unmarshal(e.do("GET", "/api/store", "", nil, nil).Body.Bytes(), &m)
			return m.Full
		}
		if get() {
			t.Fatal("cap reported full while the hook says not")
		}
		*e.cap = true
		if !get() {
			t.Fatal("cap not reported full")
		}
	})
	t.Run("[ADM-05] a settings change shows on the store at once (cache invalidated)", func(t *testing.T) {
		if rec := e.put(t, `{"store_open":true}`); rec.Code != 200 {
			t.Fatal(rec.Body)
		}
		var m struct {
			Open bool `json:"store_open"`
		}
		_ = json.Unmarshal(e.do("GET", "/api/store", "", nil, nil).Body.Bytes(), &m)
		if !m.Open {
			t.Fatal("stale store_open")
		}
	})
}

var _ = http.StatusOK
