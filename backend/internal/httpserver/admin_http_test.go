package httpserver_test

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
)

type adminOrderJSON struct {
	ID             string   `json:"id"`
	OrderNumber    string   `json:"order_number"`
	Status         string   `json:"status"`
	AllowedActions []string `json:"allowed_actions"`
	Note           *string  `json:"note"`
	VoucherCode    *string  `json:"voucher_code"`
	Customer       struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
		Email string `json:"email"`
	} `json:"customer"`
	Address struct {
		Text       string `json:"text"`
		PostalCode string `json:"postal_code"`
	} `json:"address"`
	Shipment *struct {
		Courier        string `json:"courier"`
		TrackingNumber string `json:"tracking_number"`
	} `json:"shipment"`
	AmountDuplicates []struct {
		OrderNumber string `json:"order_number"`
	} `json:"amount_duplicates"`
	Timeline []struct {
		ToStatus string  `json:"to_status"`
		Actor    string  `json:"actor"`
		Note     *string `json:"note"`
	} `json:"timeline"`
}

func TestAdminOrdersAuthHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	o := f.order()
	base := "/api/admin/orders/" + o.OrderID.String()
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/admin/orders"},
		{"GET", base},
		{"POST", base + "/approve"},
		{"POST", base + "/recover"},
		{"PATCH", base + "/shipment"},
		{"PATCH", base + "/address"},
	} {
		t.Run("[ADM-01] "+r.method+" "+r.path+" needs a session", func(t *testing.T) {
			expectErr(t, f.do(r.method, r.path, `{}`, nil), 401, "unauthenticated")
		})
	}
	t.Run("[ADM-01] a write without the CSRF header is refused and changes nothing", func(t *testing.T) {
		req := httptest.NewRequest("POST", base+"/approve", strings.NewReader(`{}`))
		req.AddCookie(f.cookie)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		expectErr(t, rec, 403, "csrf_invalid")
		if f.Status(o.OrderID) != "AWAITING_PAYMENT" {
			t.Error("the order changed")
		}
	})
}

func TestAdminOrdersHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	o := f.order()
	id := o.OrderID.String()
	base := "/api/admin/orders/" + id

	t.Run("[PAY-07] the queue lists the order with a page envelope", func(t *testing.T) {
		rec := f.admin("GET", fmt.Sprintf("/api/admin/orders?status=AWAITING_PAYMENT&amount=%d", o.TransferAmountIDR), "")
		if rec.Code != 200 {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		got := decodeJSON[struct {
			Items []struct {
				ID               string `json:"id"`
				OrderNumber      string `json:"order_number"`
				AmountDuplicates []any  `json:"amount_duplicates"`
				ItemCount        int    `json:"item_count"`
			} `json:"items"`
		}](t, rec)
		if len(got.Items) != 1 || got.Items[0].ID != id || got.Items[0].OrderNumber != o.OrderNumber || got.Items[0].AmountDuplicates == nil || got.Items[0].ItemCount != 2 {
			t.Errorf("items = %+v", got.Items)
		}
		var env map[string]json.RawMessage
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		if string(env["total"]) != "1" || string(env["page"]) != "1" || string(env["page_size"]) != "20" {
			t.Errorf("envelope total/page/page_size = %s/%s/%s, want 1/1/20", env["total"], env["page"], env["page_size"])
		}
	})
	t.Run("[ADM-09] bad paging is a 400", func(t *testing.T) {
		expectErr(t, f.admin("GET", "/api/admin/orders?page_size=101", ""), 400, "validation")
		expectErr(t, f.admin("GET", "/api/admin/orders?page=0", ""), 400, "validation")
	})
	t.Run("[ADM-04] detail is unmasked", func(t *testing.T) {
		rec := f.admin("GET", base, "")
		if rec.Code != 200 {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		a := decodeJSON[adminOrderJSON](t, rec)
		if a.ID != id || a.Customer.Phone != "6281234567890" || a.Customer.Email != "budi@example.com" || a.Address.Text != "Jl. Kopi No. 1, RT 02/RW 03" ||
			!slices.Equal(a.AllowedActions, []string{"approve", "edit_address"}) || a.AmountDuplicates == nil || a.Shipment != nil {
			t.Errorf("detail = %+v", a)
		}
	})
	t.Run("an unknown id is 404", func(t *testing.T) {
		expectErr(t, f.admin("GET", "/api/admin/orders/"+uuid.NewString(), ""), 404, "not_found")
		expectErr(t, f.admin("POST", "/api/admin/orders/"+uuid.NewString()+"/approve", `{}`), 404, "not_found")
	})
	t.Run("[PAY-18] return-to-pending without a note is a 400, wrong status a 409", func(t *testing.T) {
		expectErr(t, f.admin("POST", base+"/return-to-pending", `{}`), 400, "validation")
		expectErr(t, f.admin("POST", base+"/return-to-pending", `{"note":"belum masuk"}`), 409, "invalid_transition")
	})
	t.Run("[PAY-08] approve moves to PAID and offers process next", func(t *testing.T) {
		rec := f.admin("POST", base+"/approve", `{"note":"cocok"}`)
		if rec.Code != 200 {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		a := decodeJSON[adminOrderJSON](t, rec)
		if a.Status != "PAID" || !slices.Equal(a.AllowedActions, []string{"process", "edit_address"}) {
			t.Errorf("after approve = %s %v", a.Status, a.AllowedActions)
		}
		last := a.Timeline[len(a.Timeline)-1]
		if last.ToStatus != "PAID" || last.Actor != "ADMIN" || last.Note == nil || *last.Note != "cocok" {
			t.Errorf("timeline last = %+v", last)
		}
		if got := f.Count(`SELECT count(*) FROM audit_logs WHERE action = 'order.approve' AND actor = 'owner@roastery.id' AND entity_id = $1`, id); got != 1 {
			t.Errorf("[ADM-06] audit rows = %d, want 1 by the session's admin", got)
		}
	})
	t.Run("[PAY-08] a second approve is a 409 invalid_transition", func(t *testing.T) {
		expectErr(t, f.admin("POST", base+"/approve", ``), 409, "invalid_transition")
	})
	t.Run("[ORD-12] address edits before shipping", func(t *testing.T) {
		rec := f.admin("PATCH", base+"/address", `{"text":"Jl. Baru No. 99, Cilandak"}`)
		if rec.Code != 200 || decodeJSON[adminOrderJSON](t, rec).Address.Text != "Jl. Baru No. 99, Cilandak" {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		expectErr(t, f.admin("PATCH", base+"/address", `{"text":"short"}`), 400, "validation")
	})
	t.Run("[SHP-08] process then ship with a tracking number; the address is then locked", func(t *testing.T) {
		if rec := f.admin("POST", base+"/process", ``); rec.Code != 200 {
			t.Fatalf("process: %d %s", rec.Code, rec.Body)
		}
		expectErr(t, f.admin("PATCH", base+"/shipment", `{"courier":"JNE","service":"REG"}`), 400, "validation")
		rec := f.admin("PATCH", base+"/shipment", `{"courier":"JNE","service":"REG","tracking_number":"JNE123"}`)
		if rec.Code != 200 {
			t.Fatalf("ship: %d %s", rec.Code, rec.Body)
		}
		a := decodeJSON[adminOrderJSON](t, rec)
		if a.Status != "SHIPPED" || a.Shipment == nil || a.Shipment.TrackingNumber != "JNE123" || !slices.Equal(a.AllowedActions, []string{"complete", "edit_shipment"}) {
			t.Errorf("after ship = %s %+v %v", a.Status, a.Shipment, a.AllowedActions)
		}
		expectErr(t, f.admin("PATCH", base+"/address", `{"text":"Jl. Lain No. 5, Jakarta"}`), 409, "conflict")
	})
	t.Run("[ORD-07] complete", func(t *testing.T) {
		rec := f.admin("POST", base+"/complete", ``)
		if rec.Code != 200 || decodeJSON[adminOrderJSON](t, rec).Status != "COMPLETED" {
			t.Fatalf("complete: %d %s", rec.Code, rec.Body)
		}
	})
}

func TestAdminRefundAndRecoverHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	o := f.order()
	f.Due(o.OrderID)
	if _, err := f.Flow.ExpireDue(f.Ctx); err != nil {
		t.Fatal(err)
	}
	base := "/api/admin/orders/" + o.OrderID.String()
	t.Run("[PAY-10] recover with the stock gone is 409 out_of_stock", func(t *testing.T) {
		for i := range 4 { // 2000 g stocked, 450 g each
			f.Order(func(in *checkout.Input) {
				in.Phone, in.Email = fmt.Sprintf("08135000%04d", i), fmt.Sprintf("s%d@example.com", i)
			})
		}
		expectErr(t, f.admin("POST", base+"/recover", ``), 409, "out_of_stock")
	})
	t.Run("[PAY-10] refund-required then refunded needs a note", func(t *testing.T) {
		rec := f.admin("POST", base+"/refund-required", `{"note":"telat"}`)
		if rec.Code != 200 || decodeJSON[adminOrderJSON](t, rec).Status != "REFUND_REQUIRED" {
			t.Fatalf("refund-required: %d %s", rec.Code, rec.Body)
		}
		expectErr(t, f.admin("POST", base+"/refunded", `{}`), 400, "validation")
		rec = f.admin("POST", base+"/refunded", `{"note":"transfer balik"}`)
		if rec.Code != 200 || decodeJSON[adminOrderJSON](t, rec).Status != "REFUNDED" {
			t.Fatalf("refunded: %d %s", rec.Code, rec.Body)
		}
	})
	t.Run("[PAY-10] recover succeeds when the stock is there", func(t *testing.T) {
		g := newFlowEnv(t, nil)
		o := g.order()
		g.Due(o.OrderID)
		if _, err := g.Flow.ExpireDue(g.Ctx); err != nil {
			t.Fatal(err)
		}
		rec := g.admin("POST", "/api/admin/orders/"+o.OrderID.String()+"/recover", `{"note":"stok ada"}`)
		if rec.Code != 200 || decodeJSON[adminOrderJSON](t, rec).Status != "PAID" {
			t.Fatalf("recover: %d %s", rec.Code, rec.Body)
		}
	})
}

func TestAdminOrderShowsBuyerNoteHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	o := f.order(func(in *checkout.Input) { in.Note = "Tolong bubuk kasar" })
	a := decodeJSON[adminOrderJSON](t, f.admin("GET", "/api/admin/orders/"+o.OrderID.String(), ""))
	if a.Note == nil || *a.Note != "Tolong bubuk kasar" {
		t.Errorf("[CHK-02] admin detail note = %v", a.Note)
	}
	plain := f.order(func(in *checkout.Input) { in.Phone, in.Email = "0813-7000-0001", "plain@example.com" })
	if b := decodeJSON[adminOrderJSON](t, f.admin("GET", "/api/admin/orders/"+plain.OrderID.String(), "")); b.Note != nil {
		t.Errorf("[CHK-02] order without a note shows %q", *b.Note)
	}
	rec := f.do("GET", "/api/orders/track/"+o.TrackingToken, "", nil)
	if strings.Contains(rec.Body.String(), "bubuk kasar") {
		t.Error("[ORD-05] the public page shows the buyer's note")
	}
}
