package httpserver_test

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
)

type voucherJSON struct {
	ID             string  `json:"id"`
	Code           string  `json:"code"`
	Type           string  `json:"type"`
	Percent        *int    `json:"percent"`
	AmountIDR      *int64  `json:"amount_idr"`
	MaxDiscountIDR *int64  `json:"max_discount_idr"`
	MinSpendIDR    int64   `json:"min_spend_idr"`
	StartsAt       *string `json:"starts_at"`
	EndsAt         *string `json:"ends_at"`
	MaxTotalUses   *int    `json:"max_total_uses"`
	MaxPerBuyer    *int    `json:"max_per_buyer"`
	IsActive       bool    `json:"is_active"`
	UsedCount      int     `json:"used_count"`
	CreatedAt      string  `json:"created_at"`
}

type voucherPage struct {
	Items    []voucherJSON `json:"items"`
	Total    int           `json:"total"`
	Page     int           `json:"page"`
	PageSize int           `json:"page_size"`
}

const pct10 = `{"code":"%s","type":"PERCENT","percent":10,"max_discount_idr":25000,"min_spend_idr":50000,"max_total_uses":100,"max_per_buyer":2,"is_active":true}`

func (f *fenv) createVoucher(t *testing.T, code string) voucherJSON {
	t.Helper()
	rec := f.admin("POST", "/api/admin/vouchers", fmt.Sprintf(pct10, code))
	if rec.Code != 201 {
		t.Fatalf("create voucher %s: %d %s", code, rec.Code, rec.Body)
	}
	return decodeJSON[voucherJSON](t, rec)
}

type auditRow struct{ Actor, Action, Before, After string }

func (f *fenv) audits(t *testing.T, id string) []auditRow {
	t.Helper()
	rows, err := f.Pool.Query(t.Context(), `SELECT actor, action, COALESCE(before::text, ''), COALESCE(after::text, '') FROM audit_logs WHERE entity = 'voucher' AND entity_id = $1 ORDER BY id`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var a auditRow
		if err := rows.Scan(&a.Actor, &a.Action, &a.Before, &a.After); err != nil {
			t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

func (f *fenv) voucherRows() int { return f.Count(`SELECT count(*) FROM vouchers`) }

func TestAdminVoucherHTTPRequiresSessionAndCSRF(t *testing.T) {
	f := newFlowEnv(t, nil)
	id := uuid.NewString()
	routes := []struct{ method, path, body string }{
		{"GET", "/api/admin/vouchers", ""},
		{"POST", "/api/admin/vouchers", fmt.Sprintf(pct10, "NOAUTH")},
		{"GET", "/api/admin/vouchers/" + id, ""},
		{"PUT", "/api/admin/vouchers/" + id, fmt.Sprintf(pct10, "NOAUTH")},
		{"DELETE", "/api/admin/vouchers/" + id, ""},
	}
	for _, r := range routes {
		rec := f.do(r.method, r.path, r.body, nil)
		if rec.Code != 401 || errCode(t, rec) != "unauthenticated" {
			t.Errorf("[ADM-01] %s %s without session: %d %s", r.method, r.path, rec.Code, rec.Body)
		}
		if r.method == "GET" {
			continue
		}
		req := httptest.NewRequest(r.method, r.path, strings.NewReader(r.body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(f.cookie)
		w := httptest.NewRecorder()
		f.h.ServeHTTP(w, req)
		if w.Code != 403 || errCode(t, w) != "csrf_invalid" {
			t.Errorf("[ADM-01] %s %s without CSRF: %d %s", r.method, r.path, w.Code, w.Body)
		}
	}
	if n := f.voucherRows(); n != 0 {
		t.Errorf("[ADM-01] rejected requests created %d vouchers", n)
	}
}

func TestAdminVoucherCreateHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)

	v := f.createVoucher(t, "  hemat-10 ")
	if v.Code != "HEMAT-10" || v.Type != "PERCENT" || *v.Percent != 10 || *v.MaxDiscountIDR != 25000 || v.MinSpendIDR != 50000 ||
		*v.MaxTotalUses != 100 || *v.MaxPerBuyer != 2 || !v.IsActive || v.UsedCount != 0 || v.AmountIDR != nil || v.ID == "" || v.CreatedAt == "" {
		t.Fatalf("[DSC-01][DSC-02] created = %+v", v)
	}

	t.Run("[DSC-01] FIXED and SHIPPING types", func(t *testing.T) {
		rec := f.admin("POST", "/api/admin/vouchers", `{"code":"POTONG5K","type":"FIXED","amount_idr":5000,"min_spend_idr":0,"is_active":true,"starts_at":"2026-12-20T00:00:00Z","ends_at":"2026-12-31T00:00:00Z"}`)
		if rec.Code != 201 {
			t.Fatalf("fixed: %d %s", rec.Code, rec.Body)
		}
		fx := decodeJSON[voucherJSON](t, rec)
		if fx.Type != "FIXED" || *fx.AmountIDR != 5000 || fx.Percent != nil || !sameInstant(t, *fx.StartsAt, "2026-12-20T00:00:00Z") || !sameInstant(t, *fx.EndsAt, "2026-12-31T00:00:00Z") {
			t.Errorf("fixed = %+v", fx)
		}
		rec = f.admin("POST", "/api/admin/vouchers", `{"code":"ONGKIR","type":"SHIPPING","max_discount_idr":20000,"min_spend_idr":0,"is_active":false}`)
		if rec.Code != 201 {
			t.Fatalf("shipping: %d %s", rec.Code, rec.Body)
		}
		if sh := decodeJSON[voucherJSON](t, rec); sh.Type != "SHIPPING" || *sh.MaxDiscountIDR != 20000 || sh.IsActive {
			t.Errorf("shipping = %+v", sh)
		}
	})

	t.Run("[ADM-06] create is audited with the session email", func(t *testing.T) {
		a := f.audits(t, v.ID)
		if len(a) != 1 || a[0].Actor != "owner@roastery.id" || a[0].Action != "voucher.create" || a[0].Before != "" || !strings.Contains(a[0].After, `"HEMAT-10"`) {
			t.Errorf("audit = %+v", a)
		}
	})

	t.Run("[DSC-01] duplicate code in any case is 409 and creates nothing", func(t *testing.T) {
		before := f.voucherRows()
		expectErr(t, f.admin("POST", "/api/admin/vouchers", fmt.Sprintf(pct10, "hemat-10")), 409, "conflict")
		if n := f.voucherRows(); n != before {
			t.Errorf("rows = %d, want %d", n, before)
		}
	})

	t.Run("[DSC-01] invalid input is 400 validation and creates nothing", func(t *testing.T) {
		before := f.voucherRows()
		for name, body := range map[string]string{
			"percent 101":        `{"code":"BAD1","type":"PERCENT","percent":101,"min_spend_idr":0,"is_active":true}`,
			"percent missing":    `{"code":"BAD2","type":"PERCENT","min_spend_idr":0,"is_active":true}`,
			"fixed with percent": `{"code":"BAD3","type":"FIXED","amount_idr":1000,"percent":5,"min_spend_idr":0,"is_active":true}`,
			"code too short":     `{"code":"AB","type":"FIXED","amount_idr":1000,"min_spend_idr":0,"is_active":true}`,
			"ends before starts": `{"code":"BAD4","type":"FIXED","amount_idr":1000,"min_spend_idr":0,"is_active":true,"starts_at":"2026-12-31T00:00:00Z","ends_at":"2026-12-30T00:00:00Z"}`,
			"unknown type":       `{"code":"BAD5","type":"BOGO","min_spend_idr":0,"is_active":true}`,
		} {
			rec := f.admin("POST", "/api/admin/vouchers", body)
			if rec.Code != 400 || errCode(t, rec) != "validation" {
				t.Errorf("%s: %d %s, want 400 validation", name, rec.Code, rec.Body)
			}
		}
		if n := f.voucherRows(); n != before {
			t.Errorf("rows = %d, want %d", n, before)
		}
	})
}

func TestAdminVoucherListGetHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	a := f.createVoucher(t, "ALPHA")
	f.createVoucher(t, "ALPINE")
	f.createVoucher(t, "BETA")
	off := strings.Replace(fmt.Sprintf(pct10, "ALPHA"), `"is_active":true`, `"is_active":false`, 1)
	if rec := f.admin("PUT", "/api/admin/vouchers/"+a.ID, off); rec.Code != 200 {
		t.Fatalf("deactivate: %d %s", rec.Code, rec.Body)
	}

	t.Run("[ADM-09] paging reports total, page and page_size", func(t *testing.T) {
		p := decodeJSON[voucherPage](t, f.admin("GET", "/api/admin/vouchers?page=2&page_size=2", ""))
		if p.Total != 3 || p.Page != 2 || p.PageSize != 2 || len(p.Items) != 1 {
			t.Errorf("page = %+v", p)
		}
		d := decodeJSON[voucherPage](t, f.admin("GET", "/api/admin/vouchers", ""))
		if d.Total != 3 || d.Page != 1 || d.PageSize != 20 || len(d.Items) != 3 {
			t.Errorf("default page = %+v", d)
		}
	})
	t.Run("[ADM-09] q matches the code case-insensitively", func(t *testing.T) {
		p := decodeJSON[voucherPage](t, f.admin("GET", "/api/admin/vouchers?q=alp", ""))
		if p.Total != 2 || len(p.Items) != 2 {
			t.Errorf("q=alp: %+v", p)
		}
		if p := decodeJSON[voucherPage](t, f.admin("GET", "/api/admin/vouchers?q=zzz", "")); p.Total != 0 || len(p.Items) != 0 {
			t.Errorf("q=zzz: %+v", p)
		}
	})
	t.Run("[ADM-09] is_active filter", func(t *testing.T) {
		inactive := decodeJSON[voucherPage](t, f.admin("GET", "/api/admin/vouchers?is_active=false", ""))
		if inactive.Total != 1 || inactive.Items[0].Code != "ALPHA" || inactive.Items[0].IsActive {
			t.Errorf("inactive: %+v", inactive)
		}
		if active := decodeJSON[voucherPage](t, f.admin("GET", "/api/admin/vouchers?is_active=true", "")); active.Total != 2 {
			t.Errorf("active: %+v", active)
		}
	})
	t.Run("[ADM-09] out-of-range page size is 400", func(t *testing.T) {
		if rec := f.admin("GET", "/api/admin/vouchers?page_size=101", ""); rec.Code != 400 {
			t.Errorf("page_size=101: %d %s", rec.Code, rec.Body)
		}
		if rec := f.admin("GET", "/api/admin/vouchers?page_size=100", ""); rec.Code != 200 {
			t.Errorf("page_size=100: %d %s", rec.Code, rec.Body)
		}
	})
	t.Run("[ADM-04] get returns one voucher; unknown id is 404", func(t *testing.T) {
		g := decodeJSON[voucherJSON](t, f.admin("GET", "/api/admin/vouchers/"+a.ID, ""))
		if g.ID != a.ID || g.Code != "ALPHA" || g.IsActive {
			t.Errorf("get = %+v", g)
		}
		expectErr(t, f.admin("GET", "/api/admin/vouchers/"+uuid.NewString(), ""), 404, "not_found")
		if rec := f.admin("GET", "/api/admin/vouchers/not-a-uuid", ""); rec.Code != 400 {
			t.Errorf("malformed id: %d", rec.Code)
		}
	})
}

func TestAdminVoucherUpdateDeleteHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)

	t.Run("[DSC-02][ADM-06] update replaces fields and audits before and after", func(t *testing.T) {
		v := f.createVoucher(t, "EDITME")
		rec := f.admin("PUT", "/api/admin/vouchers/"+v.ID, `{"code":"editme2","type":"FIXED","amount_idr":7000,"min_spend_idr":10000,"is_active":true}`)
		if rec.Code != 200 {
			t.Fatalf("update: %d %s", rec.Code, rec.Body)
		}
		u := decodeJSON[voucherJSON](t, rec)
		if u.ID != v.ID || u.Code != "EDITME2" || u.Type != "FIXED" || *u.AmountIDR != 7000 || u.Percent != nil || u.MaxTotalUses != nil || u.MinSpendIDR != 10000 {
			t.Errorf("updated = %+v", u)
		}
		a := f.audits(t, v.ID)
		if len(a) != 2 || a[1].Action != "voucher.update" || a[1].Actor != "owner@roastery.id" || !strings.Contains(a[1].Before, `"EDITME"`) || !strings.Contains(a[1].After, `"EDITME2"`) {
			t.Errorf("audit = %+v", a)
		}
	})

	t.Run("[DSC-01] update: invalid body 400, unknown id 404, code clash 409, nothing changes on failure", func(t *testing.T) {
		v := f.createVoucher(t, "UPD1")
		f.createVoucher(t, "UPD2")
		expectErr(t, f.admin("PUT", "/api/admin/vouchers/"+v.ID, `{"code":"UPD1","type":"PERCENT","percent":0,"min_spend_idr":0,"is_active":true}`), 400, "validation")
		expectErr(t, f.admin("PUT", "/api/admin/vouchers/"+uuid.NewString(), fmt.Sprintf(pct10, "GHOST")), 404, "not_found")
		expectErr(t, f.admin("PUT", "/api/admin/vouchers/"+v.ID, fmt.Sprintf(pct10, "upd2")), 409, "conflict")
		if g := decodeJSON[voucherJSON](t, f.admin("GET", "/api/admin/vouchers/"+v.ID, "")); g.Code != "UPD1" {
			t.Errorf("failed update changed the voucher: %+v", g)
		}
		if n := len(f.audits(t, v.ID)); n != 1 {
			t.Errorf("failed updates were audited: %d rows", n)
		}
	})

	t.Run("[DSC-05] a used voucher reports used_count, freezes code and type, can be deactivated, cannot be deleted", func(t *testing.T) {
		v := f.createVoucher(t, "USED10")
		f.Order(func(in *checkout.Input) { in.VoucherCode = "used10" })
		if g := decodeJSON[voucherJSON](t, f.admin("GET", "/api/admin/vouchers/"+v.ID, "")); g.UsedCount != 1 {
			t.Fatalf("used_count = %d, want 1", g.UsedCount)
		}
		if l := decodeJSON[voucherPage](t, f.admin("GET", "/api/admin/vouchers?q=USED10", "")); len(l.Items) != 1 || l.Items[0].UsedCount != 1 {
			t.Errorf("list used_count = %+v", l)
		}
		expectErr(t, f.admin("PUT", "/api/admin/vouchers/"+v.ID, fmt.Sprintf(pct10, "RENAMED")), 409, "conflict")
		expectErr(t, f.admin("PUT", "/api/admin/vouchers/"+v.ID, `{"code":"USED10","type":"FIXED","amount_idr":1000,"min_spend_idr":0,"is_active":true}`), 409, "conflict")
		expectErr(t, f.admin("DELETE", "/api/admin/vouchers/"+v.ID, ""), 409, "conflict")
		if f.Count(`SELECT count(*) FROM vouchers WHERE id = $1`, v.ID) != 1 {
			t.Error("delete of a used voucher removed it")
		}
		off := strings.Replace(fmt.Sprintf(pct10, "USED10"), `"is_active":true`, `"is_active":false`, 1)
		rec := f.admin("PUT", "/api/admin/vouchers/"+v.ID, off)
		if rec.Code != 200 {
			t.Fatalf("deactivate used voucher: %d %s", rec.Code, rec.Body)
		}
		if u := decodeJSON[voucherJSON](t, rec); u.IsActive || u.UsedCount != 1 || u.Code != "USED10" {
			t.Errorf("deactivated = %+v", u)
		}
	})

	t.Run("[DSC-01][ADM-06] delete removes an unused voucher and is audited; unknown id is 404", func(t *testing.T) {
		v := f.createVoucher(t, "GONE")
		if rec := f.admin("DELETE", "/api/admin/vouchers/"+v.ID, ""); rec.Code != 204 || rec.Body.Len() != 0 {
			t.Fatalf("delete: %d %s", rec.Code, rec.Body)
		}
		expectErr(t, f.admin("GET", "/api/admin/vouchers/"+v.ID, ""), 404, "not_found")
		a := f.audits(t, v.ID)
		if len(a) != 2 || a[1].Action != "voucher.delete" || a[1].Actor != "owner@roastery.id" || a[1].After != "" || !strings.Contains(a[1].Before, `"GONE"`) {
			t.Errorf("audit = %+v", a)
		}
		expectErr(t, f.admin("DELETE", "/api/admin/vouchers/"+uuid.NewString(), ""), 404, "not_found")
	})
}
