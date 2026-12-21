package httpserver_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"smallroastery/internal/auth"
	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/inventory"
	"smallroastery/internal/settings"
	"smallroastery/internal/testutil"
)

type env struct {
	h        http.Handler
	password string
}

func newEnv(t *testing.T, secure bool) env {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	svc := auth.NewService(pool, clock.System{})
	pw, err := svc.CreateAdmin(t.Context(), "owner@roastery.id")
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.NewService(pool, clock.System{}, catalog.NoStock{})
	inv := inventory.New(pool, clock.System{}, inventory.Config{})
	return env{h: httpserver.New(httpserver.Deps{Auth: svc, Catalog: cat, Inventory: inv, Settings: settings.NewService(pool, clock.System{}), CookieSecure: secure}), password: pw}
}

func (e env) do(method, path, body string, hdr map[string]string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e env) login(t *testing.T) (*http.Cookie, string) {
	t.Helper()
	rec := e.do("POST", "/api/admin/login", `{"email":"owner@roastery.id","password":"`+e.password+`"}`, nil, nil)
	if rec.Code != 200 {
		t.Fatalf("login status = %d, body %s", rec.Code, rec.Body)
	}
	var body struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "rs_session" {
			return c, body.CSRF
		}
	}
	t.Fatal("no rs_session cookie")
	return nil, ""
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var e struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil || e.Code == "" {
		t.Fatalf("body %q is not an error object: %v", rec.Body, err)
	}
	return e.Code
}

func TestLoginLogout(t *testing.T) {
	t.Run("[ADM-01] login sets an HttpOnly SameSite=Lax cookie and never puts the token in the body", func(t *testing.T) {
		e := newEnv(t, true)
		rec := e.do("POST", "/api/admin/login", `{"email":"Owner@Roastery.id","password":"`+e.password+`"}`, nil, nil)
		if rec.Code != 200 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		c := rec.Result().Cookies()[0]
		if c.Name != "rs_session" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Value == "" {
			t.Fatalf("cookie = %+v", c)
		}
		if strings.Contains(rec.Body.String(), c.Value) {
			t.Fatal("session token leaked into the response body")
		}
		var body struct {
			Admin struct{ Email string } `json:"admin"`
			CSRF  string                 `json:"csrf_token"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body.Admin.Email != "owner@roastery.id" || body.CSRF == "" {
			t.Fatalf("body = %s", rec.Body)
		}
	})

	t.Run("[ADM-01] the Secure flag follows configuration (plain-http local development)", func(t *testing.T) {
		e := newEnv(t, false)
		rec := e.do("POST", "/api/admin/login", `{"email":"owner@roastery.id","password":"`+e.password+`"}`, nil, nil)
		if c := rec.Result().Cookies()[0]; c.Secure {
			t.Fatal("Secure must be off when configured off")
		}
	})

	t.Run("[ADM-01] wrong credentials give 401 with a stable error code and no cookie", func(t *testing.T) {
		e := newEnv(t, true)
		rec := e.do("POST", "/api/admin/login", `{"email":"owner@roastery.id","password":"nope"}`, nil, nil)
		if rec.Code != 401 || errCode(t, rec) != "invalid_credentials" || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("status %d body %s cookies %v", rec.Code, rec.Body, rec.Result().Cookies())
		}
	})

	t.Run("[ADM-01] the 11th login attempt from one IP gets 429", func(t *testing.T) {
		e := newEnv(t, true)
		var last *httptest.ResponseRecorder
		for range 11 {
			last = e.do("POST", "/api/admin/login", `{"email":"owner@roastery.id","password":"nope"}`, nil, nil)
		}
		if last.Code != 429 || errCode(t, last) != "rate_limited" {
			t.Fatalf("status %d body %s", last.Code, last.Body)
		}
	})

	t.Run("[ADM-01] malformed login body gives 400 with an error object", func(t *testing.T) {
		e := newEnv(t, true)
		rec := e.do("POST", "/api/admin/login", `{not json`, nil, nil)
		if rec.Code != 400 {
			t.Fatalf("status %d", rec.Code)
		}
		errCode(t, rec)
	})

	t.Run("[ADM-01] /me returns the session and the same CSRF token; no cookie gives 401", func(t *testing.T) {
		e := newEnv(t, true)
		cookie, csrf := e.login(t)
		rec := e.do("GET", "/api/admin/me", "", nil, cookie)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), csrf) {
			t.Fatalf("status %d body %s", rec.Code, rec.Body)
		}
		if rec := e.do("GET", "/api/admin/me", "", nil, nil); rec.Code != 401 || errCode(t, rec) != "unauthenticated" {
			t.Fatalf("status %d body %s", rec.Code, rec.Body)
		}
	})

	t.Run("[ADM-01] logout needs the CSRF token, then clears the cookie and ends the session", func(t *testing.T) {
		e := newEnv(t, true)
		cookie, csrf := e.login(t)
		if rec := e.do("POST", "/api/admin/logout", "", nil, cookie); rec.Code != 403 || errCode(t, rec) != "csrf_invalid" {
			t.Fatalf("without CSRF: status %d body %s", rec.Code, rec.Body)
		}
		if rec := e.do("POST", "/api/admin/logout", "", map[string]string{"X-CSRF-Token": "wrong"}, cookie); rec.Code != 403 {
			t.Fatalf("wrong CSRF: status %d", rec.Code)
		}
		rec := e.do("POST", "/api/admin/logout", "", map[string]string{"X-CSRF-Token": csrf}, cookie)
		if rec.Code != 204 {
			t.Fatalf("logout status %d: %s", rec.Code, rec.Body)
		}
		if cs := rec.Result().Cookies(); len(cs) != 1 || cs[0].Name != "rs_session" || cs[0].MaxAge >= 0 {
			t.Fatalf("cookie not cleared: %+v", cs)
		}
		if rec := e.do("GET", "/api/admin/me", "", nil, cookie); rec.Code != 401 {
			t.Fatalf("session still valid after logout: %d", rec.Code)
		}
	})
}

// operation is one path+method from the OpenAPI document.
type operation struct {
	method, path, id string
	secured          bool
}

func specOperations(t *testing.T) []operation {
	t.Helper()
	raw, err := os.ReadFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]map[string]yaml.Node `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var ops []operation
	for path, entries := range doc.Paths {
		for m, node := range entries {
			switch m {
			case "get", "post", "put", "delete", "patch":
				var op struct {
					OperationID string           `yaml:"operationId"`
					Security    []map[string]any `yaml:"security"`
				}
				if err := node.Decode(&op); err != nil {
					t.Fatal(err)
				}
				p := strings.NewReplacer("{id}", "0b5f5f3e-6b0f-4c56-9d3c-4f0f6f4b2a11", "{slug}", "x").Replace(path)
				ops = append(ops, operation{strings.ToUpper(m), p, op.OperationID, len(op.Security) > 0})
			}
		}
	}
	if len(ops) < 10 {
		t.Fatalf("parsed only %d operations from the spec", len(ops))
	}
	return ops
}

func TestEveryOperationHonoursItsSecurityDeclaration(t *testing.T) {
	e := newEnv(t, true)
	cookie, csrf := e.login(t)

	for _, op := range specOperations(t) {
		if op.secured {
			t.Run("[ADM-01] "+op.id+" without a session is 401", func(t *testing.T) {
				if rec := e.do(op.method, op.path, "{}", nil, nil); rec.Code != 401 {
					t.Fatalf("%s %s = %d, want 401", op.method, op.path, rec.Code)
				}
			})
			if op.method != "GET" && op.id != "adminLogout" {
				t.Run("[ADM-01] "+op.id+" with a session but no CSRF token is 403", func(t *testing.T) {
					if rec := e.do(op.method, op.path, "{}", nil, cookie); rec.Code != 403 {
						t.Fatalf("%s %s = %d, want 403", op.method, op.path, rec.Code)
					}
				})
			}
			if op.method != "GET" && op.id != "adminLogout" {
				t.Run("[ADM-01] "+op.id+" with session and CSRF reaches the handler", func(t *testing.T) {
					rec := e.do(op.method, op.path, "{}", map[string]string{"X-CSRF-Token": csrf}, cookie)
					if rec.Code == 401 || rec.Code == 403 || rec.Code == 405 {
						t.Fatalf("%s %s = %d, want to pass authentication", op.method, op.path, rec.Code)
					}
					// A 404 is fine only when a handler produced it (JSON error object); a bare mux 404 means no route.
					if rec.Code == 404 && !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
						t.Fatalf("%s %s: route not registered", op.method, op.path)
					}
				})
			}
		} else if op.id != "adminLogin" {
			t.Run("[ADM-01] "+op.id+" is public (never 401)", func(t *testing.T) {
				if rec := e.do(op.method, op.path, "{}", nil, nil); rec.Code == 401 || rec.Code == 403 {
					t.Fatalf("%s %s = %d, want public", op.method, op.path, rec.Code)
				}
			})
		}
	}
}
