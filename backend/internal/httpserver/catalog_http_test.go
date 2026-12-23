package httpserver_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/auth"
	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/testutil"
)

type stockMap map[uuid.UUID]catalog.Stock

func (m stockMap) For(_ context.Context, id uuid.UUID) (catalog.Stock, error) { return m[id], nil }

type catEnv struct {
	env
	stock  stockMap
	cookie *http.Cookie
	csrf   string
}

func newCatEnv(t *testing.T) catEnv {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC))
	svc := auth.NewService(pool, clk)
	pw, err := svc.CreateAdmin(t.Context(), "owner@roastery.id")
	if err != nil {
		t.Fatal(err)
	}
	stock := stockMap{}
	e := env{h: httpserver.New(httpserver.Deps{Auth: svc, Catalog: catalog.NewService(pool, clk, stock), CookieSecure: true}), password: pw}
	cookie, csrf := e.login(t)
	return catEnv{env: e, stock: stock, cookie: cookie, csrf: csrf}
}

func (c catEnv) admin(method, path, body string) *httptest.ResponseRecorder {
	return c.do(method, path, body, map[string]string{"X-CSRF-Token": c.csrf}, c.cookie)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	return v
}

type prod struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	IsActive bool   `json:"is_active"`
	Variants []struct {
		ID       string `json:"id"`
		SKU      string `json:"sku"`
		WeightG  int    `json:"weight_g"`
		PriceIDR int64  `json:"price_idr"`
		IsActive bool   `json:"is_active"`
	} `json:"variants"`
	Available  bool    `json:"available"`
	RoastDate  *string `json:"roast_date"`
	IsArchived bool    `json:"is_archived"`
}

const productBody = `{"slug":"guji","name":"Ethiopia Guji","type":"FILTER","series":"DAILY","origin":"Guji","process":"Washed","tasting_notes":"Jasmine",
 "variants":[{"weight_g":200,"price_idr":120000},{"weight_g":100,"price_idr":65000}]}`

func (c catEnv) create(t *testing.T, body string) prod {
	t.Helper()
	rec := c.admin("POST", "/api/admin/products", body)
	if rec.Code != 201 {
		t.Fatalf("create status %d: %s", rec.Code, rec.Body)
	}
	return decode[prod](t, rec)
}

func TestAdminProductsHTTP(t *testing.T) {
	t.Run("[CAT-01][CAT-02] create returns 201 with sorted variants and SKUs; get and list return it", func(t *testing.T) {
		c := newCatEnv(t)
		p := c.create(t, productBody)
		if p.ID == "" || p.Slug != "guji" || !p.IsActive || len(p.Variants) != 2 || p.Variants[0].WeightG != 100 || p.Variants[0].SKU != "guji-100g" {
			t.Fatalf("created = %+v", p)
		}
		if rec := c.admin("GET", "/api/admin/products/"+p.ID, ""); rec.Code != 200 || decode[prod](t, rec).Slug != "guji" {
			t.Fatalf("get: %d %s", rec.Code, rec.Body)
		}
		rec := c.admin("GET", "/api/admin/products", "")
		if items := decode[struct{ Items []prod }](t, rec).Items; rec.Code != 200 || len(items) != 1 {
			t.Fatalf("list: %d %s", rec.Code, rec.Body)
		}
	})

	t.Run("[CAT-01] validation errors are 400 'validation', a repeated slug is 409 'conflict', unknown id is 404 'not_found'", func(t *testing.T) {
		c := newCatEnv(t)
		c.create(t, productBody)
		bad := `{"slug":"Bad Slug","name":"x","type":"FILTER","series":"DAILY","origin":"Guji","process":"Washed","tasting_notes":"Jasmine","variants":[{"weight_g":100,"price_idr":1}]}`
		if rec := c.admin("POST", "/api/admin/products", bad); rec.Code != 400 || errCode(t, rec) != "validation" {
			t.Fatalf("bad slug: %d %s", rec.Code, rec.Body)
		}
		if rec := c.admin("POST", "/api/admin/products", productBody); rec.Code != 409 || errCode(t, rec) != "conflict" {
			t.Fatalf("duplicate: %d %s", rec.Code, rec.Body)
		}
		if rec := c.admin("GET", "/api/admin/products/"+uuid.NewString(), ""); rec.Code != 404 || errCode(t, rec) != "not_found" {
			t.Fatalf("unknown: %d %s", rec.Code, rec.Body)
		}
		if rec := c.admin("GET", "/api/admin/products/not-a-uuid", ""); rec.Code != 400 {
			t.Fatalf("bad id: %d %s", rec.Code, rec.Body)
		}
	})

	t.Run("[CAT-01] update replaces fields; omitted flags fall back to active and not archived", func(t *testing.T) {
		c := newCatEnv(t)
		p := c.create(t, productBody)
		rec := c.admin("PUT", "/api/admin/products/"+p.ID, `{"slug":"guji-v2","name":"Renamed","type":"ESPRESSO","series":"LIMITED","origin":"Guji","process":"Washed","tasting_notes":"Jasmine","is_archived":true}`)
		got := decode[prod](t, rec)
		if rec.Code != 200 || got.Slug != "guji-v2" || got.Name != "Renamed" || !got.IsArchived || !got.IsActive || len(got.Variants) != 2 {
			t.Fatalf("update: %d %+v", rec.Code, got)
		}
		if rec := c.admin("PUT", "/api/admin/products/"+uuid.NewString(), `{"slug":"x","name":"x","type":"FILTER","series":"DAILY","origin":"Guji","process":"Washed","tasting_notes":"Jasmine"}`); rec.Code != 404 {
			t.Fatalf("unknown id: %d", rec.Code)
		}
	})

	t.Run("[CAT-02] variants: add a weight, reject a repeated weight, change price and active flag", func(t *testing.T) {
		c := newCatEnv(t)
		p := c.create(t, productBody)
		rec := c.admin("POST", "/api/admin/products/"+p.ID+"/variants", `{"weight_g":500,"price_idr":280000}`)
		if rec.Code != 201 {
			t.Fatalf("add: %d %s", rec.Code, rec.Body)
		}
		v := decode[struct {
			ID  string `json:"id"`
			SKU string `json:"sku"`
		}](t, rec)
		if v.SKU != "guji-500g" {
			t.Fatalf("sku = %q", v.SKU)
		}
		if rec := c.admin("POST", "/api/admin/products/"+p.ID+"/variants", `{"weight_g":500,"price_idr":1}`); rec.Code != 409 {
			t.Fatalf("repeat weight: %d", rec.Code)
		}
		rec = c.admin("PUT", "/api/admin/variants/"+v.ID, `{"price_idr":290000,"is_active":false}`)
		got := decode[struct {
			PriceIDR int64 `json:"price_idr"`
			IsActive bool  `json:"is_active"`
		}](t, rec)
		if rec.Code != 200 || got.PriceIDR != 290000 || got.IsActive {
			t.Fatalf("update variant: %d %+v", rec.Code, got)
		}
		if rec := c.admin("PUT", "/api/admin/variants/"+v.ID, `{"price_idr":0}`); rec.Code != 400 {
			t.Fatalf("zero price: %d", rec.Code)
		}
		if rec := c.admin("PUT", "/api/admin/variants/"+uuid.NewString(), `{"is_active":true}`); rec.Code != 404 {
			t.Fatalf("unknown variant: %d", rec.Code)
		}
	})
}

func TestPublicCatalogHTTP(t *testing.T) {
	roast := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)

	t.Run("[CAT-08] public list is open without a session, keeps out-of-stock products, and hides inactive ones", func(t *testing.T) {
		c := newCatEnv(t)
		c.create(t, productBody)
		c.create(t, strings.Replace(productBody, `"guji"`, `"hidden"`, 1))
		var hidden prod
		for _, p := range decode[struct{ Items []prod }](t, c.admin("GET", "/api/admin/products", "")).Items {
			if p.Slug == "hidden" {
				hidden = p
			}
		}
		c.admin("PUT", "/api/admin/products/"+hidden.ID, `{"slug":"hidden","name":"x","type":"FILTER","series":"DAILY","is_active":false}`)

		rec := c.do("GET", "/api/products", "", nil, nil)
		items := decode[struct{ Items []prod }](t, rec).Items
		if rec.Code != 200 || len(items) != 1 || items[0].Slug != "guji" || items[0].Available {
			t.Fatalf("public list: %d %+v", rec.Code, items)
		}
	})

	t.Run("[CAT-04] product page shows the roast date and availability; archived is never available", func(t *testing.T) {
		c := newCatEnv(t)
		p := c.create(t, productBody)
		c.stock[uuid.MustParse(p.ID)] = catalog.Stock{Sellable: true, RoastDate: &roast}

		got := decode[prod](t, c.do("GET", "/api/products/guji", "", nil, nil))
		if !got.Available || got.RoastDate == nil || *got.RoastDate != "2026-12-18" {
			t.Fatalf("product = %+v", got)
		}
		c.admin("PUT", "/api/admin/products/"+p.ID, `{"slug":"guji","name":"x","type":"FILTER","series":"DAILY","origin":"Guji","process":"Washed","tasting_notes":"Jasmine","is_archived":true}`)
		if got := decode[prod](t, c.do("GET", "/api/products/guji", "", nil, nil)); got.Available || !got.IsArchived {
			t.Fatalf("archived product = %+v", got)
		}
	})

	t.Run("[CAT-01][CAT-09] no response carries a roast level or a relative roast age, and a client that still sends a roast level is not refused", func(t *testing.T) {
		c := newCatEnv(t)
		legacy := strings.Replace(productBody, `"tasting_notes"`, `"roast_level":"Light","tasting_notes"`, 1)
		created := decode[map[string]any](t, c.admin("POST", "/api/admin/products", legacy))
		p := c.create(t, strings.Replace(productBody, `"guji"`, `"second"`, 1))
		c.stock[uuid.MustParse(p.ID)] = catalog.Stock{Sellable: true, RoastDate: &roast}

		list := decode[struct{ Items []map[string]any }](t, c.do("GET", "/api/products", "", nil, nil)).Items
		facets := decode[struct{ Facets map[string]any }](t, c.do("GET", "/api/products", "", nil, nil)).Facets
		for name, m := range map[string]map[string]any{
			"create response": created,
			"admin detail":    decode[map[string]any](t, c.admin("GET", "/api/admin/products/"+p.ID, "")),
			"public detail":   decode[map[string]any](t, c.do("GET", "/api/products/second", "", nil, nil)),
			"list item":       list[0],
			"facets":          facets,
		} {
			for _, k := range []string{"roast_level", "roasted_days_ago"} {
				if _, ok := m[k]; ok {
					t.Errorf("%s still has %s", name, k)
				}
			}
		}
		if _, ok := facets["process"]; !ok {
			t.Errorf("facets lost process: %v", facets)
		}
		if got := decode[map[string]any](t, c.do("GET", "/api/products/second", "", nil, nil))["roast_date"]; got != "2026-12-18" {
			t.Errorf("roast_date = %v, want 2026-12-18", got)
		}
	})

	t.Run("[CAT-05] unknown and inactive slugs are 404", func(t *testing.T) {
		c := newCatEnv(t)
		p := c.create(t, productBody)
		if rec := c.do("GET", "/api/products/nope", "", nil, nil); rec.Code != 404 || errCode(t, rec) != "not_found" {
			t.Fatalf("unknown: %d %s", rec.Code, rec.Body)
		}
		c.admin("PUT", "/api/admin/products/"+p.ID, `{"slug":"guji","name":"x","type":"FILTER","series":"DAILY","is_active":false}`)
		if rec := c.do("GET", "/api/products/guji", "", nil, nil); rec.Code != 404 {
			t.Fatalf("inactive: %d", rec.Code)
		}
	})

	t.Run("[CAT-08] query filters: available=true, type, series; unknown values are 400", func(t *testing.T) {
		c := newCatEnv(t)
		a := c.create(t, productBody)
		c.create(t, strings.NewReplacer(`"guji"`, `"espresso"`, `"FILTER"`, `"ESPRESSO"`, `"DAILY"`, `"LIMITED"`).Replace(productBody))
		c.stock[uuid.MustParse(a.ID)] = catalog.Stock{Sellable: true, RoastDate: &roast}

		count := func(q string) int {
			rec := c.do("GET", "/api/products"+q, "", nil, nil)
			if rec.Code != 200 {
				t.Fatalf("%s: %d %s", q, rec.Code, rec.Body)
			}
			return len(decode[struct{ Items []prod }](t, rec).Items)
		}
		if n := count(""); n != 2 {
			t.Fatalf("all = %d", n)
		}
		if n := count("?available=true"); n != 1 {
			t.Fatalf("available = %d", n)
		}
		if n := count("?type=ESPRESSO"); n != 1 {
			t.Fatalf("type = %d", n)
		}
		if n := count("?series=DAILY"); n != 1 {
			t.Fatalf("series = %d", n)
		}
		for _, q := range []string{"?type=NOPE", "?series=NOPE", "?available=maybe"} {
			if rec := c.do("GET", "/api/products"+q, "", nil, nil); rec.Code != 400 {
				t.Fatalf("%s: %d, want 400", q, rec.Code)
			}
		}
	})
}

func TestSearchHTTP(t *testing.T) {
	type page struct {
		Items    []prod `json:"items"`
		Total    int    `json:"total"`
		Page     int    `json:"page"`
		PageSize int    `json:"page_size"`
		Facets   struct {
			Process []struct {
				Value string `json:"value"`
				Count int    `json:"count"`
			} `json:"process"`
		} `json:"facets"`
	}
	c := newCatEnv(t)
	for i, name := range []string{"Alpha Guji", "Bravo Kenya", "Charlie Huila", "Delta Guji Reserve", "Echo Papua"} {
		body := strings.NewReplacer(`"guji"`, `"p`+string(rune('a'+i))+`"`, `Ethiopia Guji`, name, `"origin":"Guji"`, `"origin":"Somewhere"`).Replace(productBody)
		c.create(t, body)
	}
	get := func(q string) (*httptest.ResponseRecorder, page) {
		rec := c.do("GET", "/api/products"+q, "", nil, nil)
		var pg page
		if rec.Code == 200 {
			pg = decode[page](t, rec)
		}
		return rec, pg
	}

	t.Run("[CAT-10] text search returns matches with total, defaults, and facets", func(t *testing.T) {
		rec, pg := get("?q=guji")
		if rec.Code != 200 || pg.Total != 2 || len(pg.Items) != 2 || pg.Page != 1 || pg.PageSize != 12 {
			t.Fatalf("%d %+v", rec.Code, pg)
		}
		if len(pg.Facets.Process) != 1 || pg.Facets.Process[0].Value != "Washed" || pg.Facets.Process[0].Count != 5 {
			t.Fatalf("facets = %+v", pg.Facets)
		}
	})

	t.Run("[CAT-10] sorting and paging work together", func(t *testing.T) {
		_, pg := get("?sort=name&page=2&page_size=2")
		if pg.Total != 5 || pg.Page != 2 || pg.PageSize != 2 || len(pg.Items) != 2 || pg.Items[0].Name != "Charlie Huila" || pg.Items[1].Name != "Delta Guji Reserve" {
			t.Fatalf("%+v", pg)
		}
		_, pg = get("?sort=name&page=9")
		if len(pg.Items) != 0 || pg.Total != 5 {
			t.Fatalf("past the end: %+v", pg)
		}
	})

	t.Run("[CAT-10] the process filter applies, and a roast_level parameter is ignored instead of filtering", func(t *testing.T) {
		if _, pg := get("?process=washed"); pg.Total != 5 {
			t.Fatalf("total = %d", pg.Total)
		}
		if _, pg := get("?process=natural"); pg.Total != 0 {
			t.Fatalf("total = %d", pg.Total)
		}
		if rec, pg := get("?roast_level=Nonexistent"); rec.Code != 200 || pg.Total != 5 {
			t.Fatalf("roast_level=Nonexistent: %d total %d, want 200 and all 5 products", rec.Code, pg.Total)
		}
	})

	t.Run("[CAT-10] invalid sort, page, and page size are 400 'validation'", func(t *testing.T) {
		for _, q := range []string{"?sort=random", "?page=0", "?page=-2", "?page_size=0", "?page_size=49", "?page=abc"} {
			rec, _ := get(q)
			if rec.Code != 400 {
				t.Errorf("%s: %d, want 400", q, rec.Code)
			}
		}
		if rec, _ := get("?sort=random"); errCode(t, rec) != "validation" {
			t.Fatalf("code = %s", rec.Body)
		}
	})

	t.Run("[CAT-10] an over-long search text is rejected", func(t *testing.T) {
		if rec, _ := get("?q=" + strings.Repeat("a", 101)); rec.Code != 400 {
			t.Fatalf("status %d", rec.Code)
		}
	})
}

func TestAdminListHTTP(t *testing.T) {
	type page struct {
		Items    []prod `json:"items"`
		Total    int    `json:"total"`
		Page     int    `json:"page"`
		PageSize int    `json:"page_size"`
		Summary  struct {
			All                  int `json:"all"`
			Active               int `json:"active"`
			Archived             int `json:"archived"`
			Inactive             int `json:"inactive"`
			WithoutPhoto         int `json:"without_photo"`
			WithoutActiveVariant int `json:"without_active_variant"`
		} `json:"summary"`
	}
	c := newCatEnv(t)
	for i, name := range []string{"Alpha", "Bravo", "Charlie", "Delta", "Echo"} {
		body := strings.NewReplacer(`"guji"`, `"p`+string(rune('a'+i))+`"`, `Ethiopia Guji`, name).Replace(productBody)
		if i == 4 {
			body = strings.Replace(body, `"origin"`, `"is_archived":true,"origin"`, 1)
		}
		if rec := c.admin("POST", "/api/admin/products", body); rec.Code != 201 {
			t.Fatalf("seed %s: %d %s", name, rec.Code, rec.Body)
		}
	}
	get := func(q string) (*httptest.ResponseRecorder, page) {
		rec := c.admin("GET", "/api/admin/products"+q, "")
		var pg page
		if rec.Code == 200 {
			pg = decode[page](t, rec)
		}
		return rec, pg
	}

	t.Run("[ADM-09] pages with total and summary", func(t *testing.T) {
		rec, pg := get("?page=2&page_size=2")
		if rec.Code != 200 || pg.Total != 5 || pg.Page != 2 || pg.PageSize != 2 || len(pg.Items) != 2 {
			t.Fatalf("%d %+v", rec.Code, pg)
		}
		if pg.Summary.All != 5 || pg.Summary.Active != 4 || pg.Summary.Archived != 1 || pg.Summary.WithoutPhoto != 5 {
			t.Fatalf("summary = %+v", pg.Summary)
		}
		if pg.Items[0].Variants == nil || len(pg.Items[0].Variants) != 2 {
			t.Fatalf("variants missing: %+v", pg.Items[0])
		}
	})

	t.Run("[ADM-09] status, search, and sort", func(t *testing.T) {
		if _, pg := get("?status=archived"); pg.Total != 1 || pg.Items[0].Name != "Echo" {
			t.Fatalf("archived = %+v", pg)
		}
		if _, pg := get("?q=char"); pg.Total != 1 || pg.Items[0].Name != "Charlie" {
			t.Fatalf("q = %+v", pg)
		}
		if _, pg := get("?sort=name&page_size=1"); pg.Items[0].Name != "Alpha" {
			t.Fatalf("sort = %+v", pg)
		}
	})

	t.Run("[ADM-09] bad parameters are a 400, not a silent default", func(t *testing.T) {
		for _, q := range []string{"?page=0", "?page_size=0", "?page_size=101", "?status=deleted", "?sort=random", "?q=" + strings.Repeat("x", 101)} {
			if rec, _ := get(q); rec.Code != 400 || errCode(t, rec) != "validation" {
				t.Errorf("%s -> %d %s", q, rec.Code, rec.Body)
			}
		}
	})

	t.Run("[ADM-01] the list needs a session", func(t *testing.T) {
		if rec := c.do("GET", "/api/admin/products?page=1", "", nil, nil); rec.Code != 401 {
			t.Fatalf("code = %d", rec.Code)
		}
	})
}
