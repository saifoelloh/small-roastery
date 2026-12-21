package httpserver_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/auth"
	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/inventory"
	"smallroastery/internal/testutil"
)

type invEnv struct {
	env
	pool   *pgxpool.Pool
	cookie *http.Cookie
	csrf   string
}

func newInvEnv(t *testing.T) invEnv {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC))
	svc := auth.NewService(pool, clk)
	pw, err := svc.CreateAdmin(t.Context(), "owner@roastery.id")
	if err != nil {
		t.Fatal(err)
	}
	inv := inventory.New(pool, clk, inventory.Config{})
	e := env{h: httpserver.New(httpserver.Deps{Auth: svc, Catalog: catalog.NewService(pool, clk, inv), Inventory: inv, CookieSecure: true}), password: pw}
	cookie, csrf := e.login(t)
	return invEnv{env: e, pool: pool, cookie: cookie, csrf: csrf}
}

func (c invEnv) admin(method, path, body string) *httptest.ResponseRecorder {
	return c.do(method, path, body, map[string]string{"X-CSRF-Token": c.csrf}, c.cookie)
}

type lotJSON struct {
	ID         string `json:"id"`
	Supplier   string `json:"supplier"`
	WeightG    int    `json:"weight_g"`
	CommittedG int    `json:"committed_g"`
	RemainingG int    `json:"remaining_g"`
	Note       string `json:"note"`
	ReceivedAt string `json:"received_at"`
}

type batchJSON struct {
	ID               string   `json:"id"`
	Status           string   `json:"status"`
	GreenG           int      `json:"green_g"`
	ExpectedRoastedG int      `json:"expected_roasted_g"`
	RoastedG         *int     `json:"roasted_g"`
	ShrinkPctActual  *float64 `json:"shrink_pct_actual"`
	RoastDate        *string  `json:"roast_date"`
}

func (c invEnv) product(t *testing.T) string {
	t.Helper()
	var id string
	err := c.pool.QueryRow(t.Context(), `INSERT INTO products (slug, name, type, series, is_active) VALUES ($1, 'Guji', 'FILTER', 'DAILY', false) RETURNING id::text`, "p-"+uuid.NewString()[:8]).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (c invEnv) lot(t *testing.T, weight int) lotJSON {
	t.Helper()
	rec := c.admin("POST", "/api/admin/green-lots", fmt.Sprintf(`{"supplier":"Gayo Farm","weight_g":%d,"price_per_kg_idr":150000,"received_at":"2026-12-20","note":"first"}`, weight))
	if rec.Code != 201 {
		t.Fatalf("create lot: %d %s", rec.Code, rec.Body)
	}
	return decode[lotJSON](t, rec)
}

func (c invEnv) plan(t *testing.T, lot, product string, green int) (int, batchJSON, string) {
	t.Helper()
	rec := c.admin("POST", "/api/admin/batches", fmt.Sprintf(`{"green_lot_id":"%s","product_id":"%s","green_g":%d,"planned_for":"2026-12-21","profile":"light"}`, lot, product, green))
	if rec.Code != 201 {
		return rec.Code, batchJSON{}, errCode(t, rec)
	}
	return rec.Code, decode[batchJSON](t, rec), ""
}

func TestInventoryHTTPRequiresSessionAndCSRF(t *testing.T) {
	c := newInvEnv(t)
	id := uuid.NewString()
	routes := []struct{ method, path, body string }{
		{"GET", "/api/admin/green-lots", ""},
		{"POST", "/api/admin/green-lots", `{}`},
		{"GET", "/api/admin/green-lots/" + id, ""},
		{"PUT", "/api/admin/green-lots/" + id, `{}`},
		{"DELETE", "/api/admin/green-lots/" + id, ""},
		{"GET", "/api/admin/batches", ""},
		{"POST", "/api/admin/batches", `{}`},
		{"POST", "/api/admin/batches/" + id + "/complete", `{}`},
		{"POST", "/api/admin/batches/" + id + "/cancel", ""},
		{"POST", "/api/admin/stock/adjust", `{}`},
		{"GET", "/api/admin/inventory/report", ""},
	}
	for _, r := range routes {
		if rec := c.do(r.method, r.path, r.body, nil, nil); rec.Code != 401 {
			t.Errorf("[ADM-04] %s %s without session: %d", r.method, r.path, rec.Code)
		}
		if r.method == "GET" {
			continue
		}
		if rec := c.do(r.method, r.path, r.body, nil, c.cookie); rec.Code != 403 || errCode(t, rec) != "csrf_invalid" {
			t.Errorf("[ADM-04] %s %s without CSRF token: %d %s", r.method, r.path, rec.Code, rec.Body)
		}
	}
	if rec := c.admin("GET", "/api/admin/inventory/report", ""); rec.Code != 200 {
		t.Fatalf("[ADM-04] with session: %d %s", rec.Code, rec.Body)
	}
}

func TestInventoryHTTPLots(t *testing.T) {
	c := newInvEnv(t)
	lot := c.lot(t, 1000)
	if lot.ID == "" || lot.WeightG != 1000 || lot.RemainingG != 1000 || lot.CommittedG != 0 || lot.Note != "first" || lot.ReceivedAt != "2026-12-20" {
		t.Fatalf("[INV-01] created: %+v", lot)
	}
	if rec := c.admin("GET", "/api/admin/green-lots/"+lot.ID, ""); rec.Code != 200 || decode[lotJSON](t, rec).Supplier != "Gayo Farm" {
		t.Fatalf("[INV-01] get: %d %s", rec.Code, rec.Body)
	}
	rec := c.admin("GET", "/api/admin/green-lots?q=gayo&page=1&page_size=5", "")
	if page := decode[struct {
		Items    []lotJSON
		Total    int
		PageSize int `json:"page_size"`
	}](t, rec); rec.Code != 200 || page.Total != 1 || len(page.Items) != 1 || page.PageSize != 5 {
		t.Fatalf("[INV-01] list: %d %s", rec.Code, rec.Body)
	}
	for _, q := range []string{"page_size=0", "page_size=101", "page=0"} {
		if rec := c.admin("GET", "/api/admin/green-lots?"+q, ""); rec.Code != 400 || errCode(t, rec) != "validation" {
			t.Errorf("[INV-01] %s: %d %s", q, rec.Code, rec.Body)
		}
	}

	for name, body := range map[string]string{
		"weight 0":       `{"supplier":"x","weight_g":0,"price_per_kg_idr":1,"received_at":"2026-12-20"}`,
		"weight too big": `{"supplier":"x","weight_g":10000001,"price_per_kg_idr":1,"received_at":"2026-12-20"}`,
		"price 0":        `{"supplier":"x","weight_g":1,"price_per_kg_idr":0,"received_at":"2026-12-20"}`,
		"supplier long":  `{"supplier":"` + strings.Repeat("s", 121) + `","weight_g":1,"price_per_kg_idr":1,"received_at":"2026-12-20"}`,
		"supplier blank": `{"supplier":"  ","weight_g":1,"price_per_kg_idr":1,"received_at":"2026-12-20"}`,
		"note too long":  `{"supplier":"x","weight_g":1,"price_per_kg_idr":1,"received_at":"2026-12-20","note":"` + strings.Repeat("n", 501) + `"}`,
	} {
		if rec := c.admin("POST", "/api/admin/green-lots", body); rec.Code != 400 || errCode(t, rec) != "validation" {
			t.Errorf("[INV-01] %s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := c.admin("POST", "/api/admin/green-lots", `{not json`); rec.Code != 400 {
		t.Errorf("malformed body: %d", rec.Code)
	}
	if rec := c.admin("GET", "/api/admin/green-lots/"+uuid.NewString(), ""); rec.Code != 404 || errCode(t, rec) != "not_found" {
		t.Errorf("unknown lot: %d %s", rec.Code, rec.Body)
	}
	if rec := c.admin("GET", "/api/admin/green-lots/nope", ""); rec.Code != 400 {
		t.Errorf("bad id: %d", rec.Code)
	}

	p := c.product(t)
	if code, _, _ := c.plan(t, lot.ID, p, 600); code != 201 {
		t.Fatal("plan")
	}
	upd := func(w int) *httptest.ResponseRecorder {
		return c.admin("PUT", "/api/admin/green-lots/"+lot.ID, fmt.Sprintf(`{"supplier":"Gayo Farm","weight_g":%d,"price_per_kg_idr":150000,"received_at":"2026-12-20"}`, w))
	}
	if rec := upd(599); rec.Code != 409 || errCode(t, rec) != "conflict" {
		t.Fatalf("[INV-15] below committed: %d %s", rec.Code, rec.Body)
	}
	if rec := upd(600); rec.Code != 200 || decode[lotJSON](t, rec).RemainingG != 0 {
		t.Fatalf("[INV-15] == committed: %d %s", rec.Code, rec.Body)
	}
	if rec := c.admin("DELETE", "/api/admin/green-lots/"+lot.ID, ""); rec.Code != 409 {
		t.Fatalf("[INV-01] delete lot with batches: %d", rec.Code)
	}
	free := c.lot(t, 10)
	if rec := c.admin("DELETE", "/api/admin/green-lots/"+free.ID, ""); rec.Code != 204 {
		t.Fatalf("[INV-01] delete: %d", rec.Code)
	}
	if rec := c.admin("DELETE", "/api/admin/green-lots/"+free.ID, ""); rec.Code != 404 {
		t.Fatalf("[INV-01] delete again: %d", rec.Code)
	}
}

func TestInventoryHTTPBatchesAndStock(t *testing.T) {
	c := newInvEnv(t)
	lot := c.lot(t, 1000)
	p := c.product(t)

	code, b, _ := c.plan(t, lot.ID, p, 1000)
	if code != 201 || b.Status != "PLANNED" || b.ExpectedRoastedG != 850 || b.RoastedG != nil || b.ShrinkPctActual != nil || b.RoastDate != nil {
		t.Fatalf("[INV-02] plan: %d %+v", code, b)
	}
	if code, _, ec := c.plan(t, lot.ID, p, 1); code != 409 || ec != "lot_exceeded" {
		t.Fatalf("[INV-06] over the lot: %d %s", code, ec)
	}
	if code, _, ec := c.plan(t, lot.ID, p, 0); code != 400 || ec != "validation" {
		t.Fatalf("[INV-02] green 0: %d %s", code, ec)
	}
	if code, _, ec := c.plan(t, uuid.NewString(), p, 1); code != 404 || ec != "not_found" {
		t.Fatalf("[INV-02] unknown lot: %d %s", code, ec)
	}
	if code, _, ec := c.plan(t, lot.ID, uuid.NewString(), 1); code != 404 {
		t.Fatalf("[INV-16] unknown product: %d %s", code, ec)
	}

	path := "/api/admin/batches/" + b.ID
	if rec := c.admin("POST", path+"/complete", `{"roasted_g":1001,"roast_date":"2026-12-21"}`); rec.Code != 400 || errCode(t, rec) != "validation" {
		t.Fatalf("[E-09] roasted above green: %d %s", rec.Code, rec.Body)
	}
	if rec := c.admin("POST", "/api/admin/batches/"+uuid.NewString()+"/complete", `{"roasted_g":10,"roast_date":"2026-12-21"}`); rec.Code != 404 {
		t.Fatalf("unknown batch: %d", rec.Code)
	}
	rec := c.admin("POST", path+"/complete", `{"roasted_g":840,"roast_date":"2026-12-21"}`)
	done := decode[batchJSON](t, rec)
	if rec.Code != 200 || done.Status != "ROASTED" || done.RoastedG == nil || *done.RoastedG != 840 || done.ShrinkPctActual == nil || *done.ShrinkPctActual != 16 || done.RoastDate == nil || *done.RoastDate != "2026-12-21" {
		t.Fatalf("[INV-04] complete: %d %s", rec.Code, rec.Body)
	}
	if rec := c.admin("POST", path+"/complete", `{"roasted_g":840,"roast_date":"2026-12-21"}`); rec.Code != 409 {
		t.Fatalf("[INV-05] complete twice: %d", rec.Code)
	}
	if rec := c.admin("POST", path+"/cancel", ""); rec.Code != 409 {
		t.Fatalf("[INV-02] cancel ROASTED: %d", rec.Code)
	}

	list := c.admin("GET", "/api/admin/batches?status=ROASTED&product_id="+p, "")
	if page := decode[struct {
		Items []batchJSON
		Total int
	}](t, list); list.Code != 200 || page.Total != 1 || page.Items[0].ID != b.ID {
		t.Fatalf("list: %d %s", list.Code, list.Body)
	}
	if rec := c.admin("GET", "/api/admin/batches?status=NOPE", ""); rec.Code != 400 {
		t.Fatalf("bad status filter: %d", rec.Code)
	}

	// stock
	adj := func(batch string, g int, reason string) *httptest.ResponseRecorder {
		return c.admin("POST", "/api/admin/stock/adjust", fmt.Sprintf(`{"batch_id":"%s","grams":%d,"reason":%q}`, batch, g, reason))
	}
	type stockJSON struct {
		OnHandG    int `json:"on_hand_g"`
		ReservedG  int `json:"reserved_g"`
		AvailableG int `json:"available_g"`
	}
	if rec := adj(b.ID, -10, "ab"); rec.Code != 400 || errCode(t, rec) != "validation" {
		t.Fatalf("[INV-08] short reason: %d %s", rec.Code, rec.Body)
	}
	if rec := adj(b.ID, 0, "recount"); rec.Code != 400 {
		t.Fatalf("zero grams: %d", rec.Code)
	}
	if rec := adj(b.ID, -841, "spilled"); rec.Code != 409 || errCode(t, rec) != "conflict" {
		t.Fatalf("[INV-09] negative stock: %d %s", rec.Code, rec.Body)
	}
	if rec := adj(uuid.NewString(), 5, "recount"); rec.Code != 404 {
		t.Fatalf("unknown batch: %d", rec.Code)
	}
	rec = adj(b.ID, -40, "spilled")
	if st := decode[stockJSON](t, rec); rec.Code != 200 || st.OnHandG != 800 || st.AvailableG != 800 || st.ReservedG != 0 {
		t.Fatalf("[INV-08] adjust: %d %s", rec.Code, rec.Body)
	}

	// cancel planned
	l2 := c.lot(t, 100)
	_, pl, _ := c.plan(t, l2.ID, p, 100)
	if rec := c.admin("POST", "/api/admin/batches/"+pl.ID+"/cancel", ""); rec.Code != 200 || decode[batchJSON](t, rec).Status != "CANCELLED" {
		t.Fatalf("[INV-02] cancel: %d %s", rec.Code, rec.Body)
	}
	if rec := c.admin("POST", "/api/admin/batches/"+pl.ID+"/cancel", ""); rec.Code != 409 {
		t.Fatalf("cancel twice: %d", rec.Code)
	}

	var actor string
	if err := c.pool.QueryRow(t.Context(), `SELECT actor FROM audit_logs WHERE action = 'inventory.stock.adjust'`).Scan(&actor); err != nil || actor != "owner@roastery.id" {
		t.Fatalf("[ADM-06] audit actor %q: %v", actor, err)
	}

	rep := c.admin("GET", "/api/admin/inventory/report", "")
	r := decode[struct {
		Lots []struct {
			RemainingG int `json:"remaining_g"`
		}
		Batches []struct {
			BatchID         string   `json:"batch_id"`
			OnHandG         int      `json:"on_hand_g"`
			AvailableG      int      `json:"available_g"`
			ShrinkPctActual *float64 `json:"shrink_pct_actual"`
			RoastDate       string   `json:"roast_date"`
		}
	}](t, rep)
	if rep.Code != 200 || len(r.Lots) != 2 || len(r.Batches) != 1 || r.Batches[0].OnHandG != 800 || r.Batches[0].ShrinkPctActual == nil || r.Batches[0].RoastDate != "2026-12-21" {
		t.Fatalf("[INV-13] report: %d %s", rep.Code, rep.Body)
	}
}
