package httpserver_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestBatchAndReportCarryCostHTTP(t *testing.T) { // INV-14
	c := newInvEnv(t)
	lot := c.lot(t, 1000) // 150000 / kg
	_, b, _ := c.plan(t, lot.ID, c.product(t), 500)
	list := decode[struct {
		Items []map[string]json.RawMessage `json:"items"`
	}](t, c.admin("GET", "/api/admin/batches", ""))
	if len(list.Items) != 1 || string(list.Items[0]["cost_idr"]) != "75000" || string(list.Items[0]["cost_per_kg_roasted_idr"]) != "null" {
		t.Fatalf("[INV-14] planned batch cost fields: %v", list.Items)
	}
	rec := c.admin("POST", "/api/admin/batches/"+b.ID+"/complete", `{"roasted_g":400,"roast_date":"2026-12-21"}`)
	var done map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &done); err != nil || rec.Code != 200 || string(done["cost_idr"]) != "75000" || string(done["cost_per_kg_roasted_idr"]) != "187500" {
		t.Fatalf("[INV-14] completed batch: %d %s", rec.Code, rec.Body)
	}
	rep := decode[struct {
		Batches []map[string]json.RawMessage `json:"batches"`
	}](t, c.admin("GET", "/api/admin/inventory/report", ""))
	if len(rep.Batches) != 1 || string(rep.Batches[0]["cost_idr"]) != "75000" || string(rep.Batches[0]["cost_per_kg_roasted_idr"]) != "187500" {
		t.Fatalf("[INV-14] report line: %v", rep.Batches)
	}
}

func TestClaimExtendedAndEditActionsHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	o := f.Order()
	track := func() (extended bool) {
		rec := f.do("GET", "/api/orders/track/"+o.TrackingToken, "", nil)
		var v struct {
			Claim struct {
				Extended *bool `json:"extended"`
			} `json:"claim"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil || v.Claim.Extended == nil {
			t.Fatalf("[PAY-15] claim.extended missing: %d %s", rec.Code, rec.Body)
		}
		return *v.Claim.Extended
	}
	if track() {
		t.Error("[PAY-15] extended before any claim")
	}
	if rec := f.do("POST", "/api/orders/track/"+o.TrackingToken+"/claim-payment", `{}`, nil); rec.Code != 200 {
		t.Fatalf("claim: %d %s", rec.Code, rec.Body)
	}
	if !track() {
		t.Error("[PAY-15] not extended after the first claim")
	}

	actions := func() []string {
		rec := f.admin("GET", "/api/admin/orders/"+o.OrderID.String(), "")
		var a struct {
			AllowedActions []string `json:"allowed_actions"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
			t.Fatal(err)
		}
		return a.AllowedActions
	}
	if got := actions(); !slices.Contains(got, "edit_address") || slices.Contains(got, "edit_shipment") || !slices.Contains(got, "approve") {
		t.Errorf("[ORD-12] PAYMENT_REVIEW allowed_actions = %v", got)
	}
	f.Exec(fmt.Sprintf(`UPDATE orders SET status = 'SHIPPED', paid_at = now() WHERE id = '%s'`, o.OrderID))
	if got := actions(); !slices.Contains(got, "edit_shipment") || slices.Contains(got, "edit_address") || !slices.Contains(got, "complete") {
		t.Errorf("[SHP-15] SHIPPED allowed_actions = %v", got)
	}
	if body := f.admin("GET", "/api/admin/orders/"+o.OrderID.String(), "").Body.String(); strings.Contains(body, `"allowed_actions":null`) {
		t.Errorf("allowed_actions must stay an array: %s", body)
	}
}

func TestDashboardProductsWithoutPhotoHTTP(t *testing.T) { // CR-14
	f := newFlowEnv(t, nil)
	get := func() int {
		var d struct {
			N *int `json:"products_without_photo"`
		}
		rec := f.admin("GET", "/api/admin/dashboard", "")
		if err := json.Unmarshal(rec.Body.Bytes(), &d); err != nil || d.N == nil {
			t.Fatalf("[ADM-03] products_without_photo missing: %d %s", rec.Code, rec.Body)
		}
		return *d.N
	}
	base := get()
	f.Exec(`INSERT INTO products (slug, name, type, series, origin, process, roast_level, tasting_notes, is_active, image_paths) VALUES ('np-1', 'np', 'FILTER', 'DAILY', 'Gayo', 'Honey', 'Medium', 'sweet', true, '{}')`)
	if got := get(); got != base+1 {
		t.Errorf("[ADM-03] products_without_photo = %d, want %d", got, base+1)
	}
}
