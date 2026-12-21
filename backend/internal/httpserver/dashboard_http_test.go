package httpserver_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"smallroastery/internal/orderflow/orderflowtest"
)

func TestAdminDashboardHTTPRequiresSession(t *testing.T) {
	f := newFlowEnv(t, nil)
	rec := f.do("GET", "/api/admin/dashboard", "", nil)
	if rec.Code != 401 || errCode(t, rec) != "unauthenticated" {
		t.Errorf("[ADM-01] dashboard without session: %d %s", rec.Code, rec.Body)
	}
}

func TestAdminDashboardHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	f.Order() // awaiting payment, reserves 450 g, takes one quota slot
	paid := f.Order()
	if rec := f.admin("POST", "/api/admin/orders/"+paid.OrderID.String()+"/approve", `{}`); rec.Code != 200 {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body)
	}

	t.Run("[ADM-03] before the promise is over", func(t *testing.T) {
		rec := f.admin("GET", "/api/admin/dashboard", "")
		if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("status %d type %q body %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
		}
		var got map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want := map[string]string{
			"awaiting_payment_count": `1`,
			"payment_review_count":   `0`,
			"to_process_count":       `1`,
			"late_shipping_count":    `0`,
			"late_shipping":          `[]`,
			"today_quota":            `{"cap":100,"date":"2026-12-22","used":2}`,
		}
		for k, w := range want {
			if string(got[k]) != w {
				t.Errorf("[ADM-03] %s = %s, want %s", k, got[k], w)
			}
		}
		var stock []struct {
			ProductName string `json:"product_name"`
			OnHandG     int    `json:"on_hand_g"`
			ReservedG   int    `json:"reserved_g"`
			AvailableG  int    `json:"available_g"`
		}
		if err := json.Unmarshal(got["roasted_stock"], &stock); err != nil {
			t.Fatal(err)
		}
		if len(stock) != 1 || stock[0].ProductName != "Gayo Honey" || stock[0].OnHandG != 1550 || stock[0].ReservedG != 450 || stock[0].AvailableG != 1100 {
			t.Errorf("[ADM-03] roasted_stock = %+v, want one product 1550/450/1100 (2000 g - 450 sold; 450 g reserved)", stock)
		}
	})

	t.Run("[SHP-12] once the promised day is over the paid order is listed with its promise", func(t *testing.T) {
		f.Clk.Set(f.Clk.Now().Add(24 * time.Hour)) // Wednesday 10:00 Jakarta
		rec := f.admin("GET", "/api/admin/dashboard", "")
		var got struct {
			LateCount int `json:"late_shipping_count"`
			Late      []struct {
				ID               string  `json:"id"`
				OrderNumber      string  `json:"order_number"`
				Status           string  `json:"status"`
				PaidAt           *string `json:"paid_at"`
				PromisedShipDate string  `json:"promised_ship_date"`
			} `json:"late_shipping"`
			Quota struct {
				Date string `json:"date"`
				Used int    `json:"used"`
			} `json:"today_quota"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if got.LateCount != 1 || len(got.Late) != 1 {
			t.Fatalf("late = %+v", got)
		}
		l := got.Late[0]
		if l.ID != paid.OrderID.String() || l.OrderNumber != paid.OrderNumber || l.Status != "PAID" || l.PaidAt == nil || l.PromisedShipDate != "2026-12-22" {
			t.Errorf("late order = %+v", l)
		}
		if got.Quota.Date != "2026-12-23" || got.Quota.Used != 0 {
			t.Errorf("quota = %+v, want a fresh counter for 2026-12-23", got.Quota)
		}
	})
}

func TestAdminDashboardHTTPEmptyListsAreArrays(t *testing.T) {
	f := newFlowEnvOn(t, orderflowtest.New(t), nil)
	rec := f.admin("GET", "/api/admin/dashboard", "")
	var got map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if string(got["roasted_stock"]) != `[]` || string(got["late_shipping"]) != `[]` {
		t.Errorf("[ADM-03] roasted_stock = %s, late_shipping = %s, want []", got["roasted_stock"], got["late_shipping"])
	}
}
