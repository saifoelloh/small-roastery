package httpserver_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/auth"
	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/testutil"
)

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// newDescEnv is newCatEnv plus the pool, for tests that must write to the database directly.
func newDescEnv(t *testing.T) (catEnv, *pgxpool.Pool) {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC))
	svc := auth.NewService(pool, clk)
	pw, err := svc.CreateAdmin(t.Context(), "owner@roastery.id")
	if err != nil {
		t.Fatal(err)
	}
	e := env{h: httpserver.New(httpserver.Deps{Auth: svc, Catalog: catalog.NewService(pool, clk, stockMap{}), CookieSecure: true}), password: pw}
	cookie, csrf := e.login(t)
	return catEnv{env: e, stock: stockMap{}, cookie: cookie, csrf: csrf}, pool
}

type descProd struct {
	Description     string `json:"description"`
	DescriptionHTML string `json:"description_html"`
	DescriptionText string `json:"description_text"`
}

func TestDescriptionHTTP(t *testing.T) {
	body := func(desc string) string {
		return `{"slug":"guji","name":"Ethiopia Guji","type":"FILTER","series":"DAILY","origin":"Guji","process":"Washed","roast_level":"Light","tasting_notes":"Jasmine","description":` + jsonString(desc) +
			`,"variants":[{"weight_g":100,"price_idr":65000}]}`
	}

	t.Run("[CAT-12] the public product carries the Markdown, its rendered HTML, and its plain text", func(t *testing.T) {
		c := newCatEnv(t)
		c.create(t, body("Notes of **cherry**.\n\n- jasmine\n- honey"))
		got := decode[descProd](t, c.do("GET", "/api/products/guji", "", nil, nil))
		if got.Description != "Notes of **cherry**.\n\n- jasmine\n- honey" {
			t.Errorf("description = %q, want the stored Markdown", got.Description)
		}
		if !strings.Contains(got.DescriptionHTML, "<strong>cherry</strong>") || !strings.Contains(got.DescriptionHTML, "<li>honey</li>") {
			t.Errorf("description_html = %q", got.DescriptionHTML)
		}
		if got.DescriptionText != "Notes of cherry. jasmine honey" {
			t.Errorf("description_text = %q", got.DescriptionText)
		}
	})

	t.Run("[CAT-12] an empty description gives empty HTML and text, not null", func(t *testing.T) {
		c := newCatEnv(t)
		c.create(t, `{"slug":"guji","name":"Ethiopia Guji","type":"FILTER","series":"DAILY","origin":"Guji","process":"Washed","roast_level":"Light","tasting_notes":"Jasmine","variants":[{"weight_g":100,"price_idr":65000}]}`)
		rec := c.do("GET", "/api/products/guji", "", nil, nil)
		if !strings.Contains(rec.Body.String(), `"description_html":""`) || !strings.Contains(rec.Body.String(), `"description_text":""`) {
			t.Errorf("body = %s", rec.Body)
		}
	})

	t.Run("[CAT-12] raw HTML from the admin is a 400 'validation' on create and update", func(t *testing.T) {
		c := newCatEnv(t)
		if rec := c.admin("POST", "/api/admin/products", body("<script>alert(1)</script>")); rec.Code != 400 || errCode(t, rec) != "validation" {
			t.Fatalf("create: %d %s", rec.Code, rec.Body)
		}
		p := c.create(t, body("fine"))
		if rec := c.admin("PUT", "/api/admin/products/"+p.ID, body("a <b>b</b>")); rec.Code != 400 || errCode(t, rec) != "validation" {
			t.Fatalf("update: %d %s", rec.Code, rec.Body)
		}
	})

	t.Run("[CAT-12] a stored script never reaches the public HTML even if it got into the database", func(t *testing.T) {
		c, pool := newDescEnv(t)
		p := c.create(t, body("fine"))
		if _, err := pool.Exec(t.Context(), `UPDATE products SET description = $1 WHERE id = $2`, "<script>alert(1)</script>[x](javascript:alert(1))", p.ID); err != nil {
			t.Fatal(err)
		}
		rec := c.do("GET", "/api/products/guji", "", nil, nil)
		got := strings.ToLower(decode[descProd](t, rec).DescriptionHTML)
		if strings.Contains(got, "<script") || strings.Contains(got, "javascript:") {
			t.Errorf("unsafe HTML served: %q", got)
		}
	})
}
