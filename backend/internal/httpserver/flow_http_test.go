package httpserver_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"smallroastery/internal/auth"
	"smallroastery/internal/captcha"
	"smallroastery/internal/checkout"
	"smallroastery/internal/clock"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/orderflow/orderflowtest"
)

// fenv serves the order life cycle endpoints over the real services of orderflowtest on one database.
type fenv struct {
	*orderflowtest.Env
	h      http.Handler
	cookie *http.Cookie
	csrf   string
}

func newFlowEnv(t *testing.T, limits *httpserver.OrderLimits) *fenv {
	t.Helper()
	return newFlowEnvOn(t, orderflowtest.NewStocked(t), limits)
}

func newFlowEnvOn(t *testing.T, e *orderflowtest.Env, limits *httpserver.OrderLimits) *fenv {
	t.Helper()
	authSvc := auth.NewService(e.Pool, e.Clk)
	pw, err := authSvc.CreateAdmin(e.Ctx, "owner@roastery.id")
	if err != nil {
		t.Fatal(err)
	}
	h := httpserver.New(httpserver.Deps{
		Auth: authSvc, Checkout: e.Checkout, Flow: e.Flow, Discount: e.Disc, Settings: e.Settings, Clock: e.Clk,
		Captcha: captcha.NewFakeVerifier(), OrderLimits: limits, CookieSecure: true, TrustProxy: true,
	})
	f := &fenv{Env: e, h: h}
	rec := f.do("POST", "/api/admin/login", `{"email":"owner@roastery.id","password":"`+pw+`"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	var body struct {
		CSRF string `json:"csrf_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == "rs_session" {
			f.cookie = c
		}
	}
	f.csrf = body.CSRF
	return f
}

func (f *fenv) do(method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

// admin calls an admin route with the session cookie and CSRF token.
func (f *fenv) admin(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", f.csrf)
	req.AddCookie(f.cookie)
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func (f *fenv) order(mod ...func(*checkout.Input)) checkout.Created { return f.Order(mod...) }

type timelineJSON struct {
	FromStatus *string `json:"from_status"`
	ToStatus   string  `json:"to_status"`
	Actor      string  `json:"actor"`
	CreatedAt  string  `json:"created_at"`
}

type claimJSON struct {
	CanClaim     bool    `json:"can_claim"`
	CanUndo      bool    `json:"can_undo"`
	UndoDeadline *string `json:"undo_deadline"`
	ClaimCount   int     `json:"claim_count"`
	NextClaimAt  *string `json:"next_claim_at"`
	AdminNote    *string `json:"admin_note"`
}

type viewJSON struct {
	OrderNumber       string  `json:"order_number"`
	Status            string  `json:"status"`
	ExpiresAt         string  `json:"expires_at"`
	PaidAt            *string `json:"paid_at"`
	EstShipDate       string  `json:"est_ship_date"`
	SubtotalIDR       int64   `json:"subtotal_idr"`
	ShippingCostIDR   int64   `json:"shipping_cost_idr"`
	TransferAmountIDR int64   `json:"transfer_amount_idr"`
	UniqueCode        int     `json:"unique_code"`
	CustomerName      string  `json:"customer_name"`
	PhoneMasked       string  `json:"phone_masked"`
	EmailMasked       string  `json:"email_masked"`
	AddressMasked     string  `json:"address_masked"`
	Items             []struct {
		Name         string `json:"name"`
		WeightG      int    `json:"weight_g"`
		UnitPrice    int64  `json:"unit_price_idr"`
		Quantity     int    `json:"quantity"`
		LineTotalIDR int64  `json:"line_total_idr"`
	} `json:"items"`
	Shipping struct {
		Courier string `json:"courier"`
		Class   string `json:"class"`
		ETDText string `json:"etd_text"`
	} `json:"shipping"`
	Shipment *struct {
		TrackingNumber string `json:"tracking_number"`
	} `json:"shipment"`
	BankAccounts []struct {
		AccountNumber string `json:"account_number"`
	} `json:"bank_accounts"`
	Timeline []timelineJSON `json:"timeline"`
	Claim    claimJSON      `json:"claim"`
}

func TestTrackHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	o := f.order()

	rec := f.do("GET", "/api/orders/track/"+o.TrackingToken, "", nil)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("[ORD-05] status %d type %q body %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	v := decodeJSON[viewJSON](t, rec)
	if v.OrderNumber != o.OrderNumber || v.Status != "AWAITING_PAYMENT" || v.SubtotalIDR != 210000 || v.ShippingCostIDR != 15000 ||
		v.TransferAmountIDR != 225000+int64(o.UniqueCode) || v.UniqueCode != o.UniqueCode {
		t.Errorf("[ORD-05] view = %+v", v)
	}
	if v.CustomerName != "Budi Santoso" || v.PhoneMasked != "****7890" || v.EmailMasked != "b***@example.com" || v.AddressMasked != "12430" {
		t.Errorf("[ORD-05] masked data = %q %q %q %q", v.CustomerName, v.PhoneMasked, v.EmailMasked, v.AddressMasked)
	}
	if len(v.Items) != 2 || v.Items[0].WeightG != 100 || v.Items[0].Quantity != 2 || v.Items[0].LineTotalIDR != 100000 || v.Items[1].WeightG != 250 {
		t.Errorf("[ORD-05] items = %+v", v.Items)
	}
	if v.Shipping.Courier != "JNE" || v.Shipping.Class != "REGULAR" || v.Shipping.ETDText != "2 - 3 days" || v.Shipment != nil || v.PaidAt != nil {
		t.Errorf("[ORD-11] shipping/shipment = %+v / %+v", v.Shipping, v.Shipment)
	}
	if v.EstShipDate != o.EstShipDate.Format("2006-01-02") {
		t.Errorf("[ORD-11] est_ship_date = %q, want %s", v.EstShipDate, o.EstShipDate.Format("2006-01-02"))
	}
	if len(v.BankAccounts) != 1 || v.BankAccounts[0].AccountNumber != "1234567890" {
		t.Errorf("[PAY-06] bank accounts = %+v", v.BankAccounts)
	}
	if len(v.Timeline) != 1 || v.Timeline[0].FromStatus != nil || v.Timeline[0].ToStatus != "AWAITING_PAYMENT" || v.Timeline[0].Actor != "BUYER" {
		t.Errorf("[ORD-11] timeline = %+v", v.Timeline)
	}
	if !v.Claim.CanClaim || v.Claim.CanUndo || v.Claim.ClaimCount != 0 {
		t.Errorf("[PAY-13] claim = %+v", v.Claim)
	}
	body := rec.Body.String()
	for _, secret := range []string{"Jl. Kopi", "081234567890", "budi@example.com", "FAKE-JKT-CILANDAK", o.OrderID.String(), o.TrackingToken} {
		if strings.Contains(body, secret) {
			t.Errorf("[ORD-05] response leaks %q", secret)
		}
	}
	var keys map[string]json.RawMessage
	_ = json.Unmarshal(rec.Body.Bytes(), &keys)
	for _, k := range []string{"id", "email", "phone", "address", "tracking_token", "note"} {
		if _, bad := keys[k]; bad {
			t.Errorf("[ORD-05] response has the private key %q", k)
		}
	}

	t.Run("[ORD-06][E-11] unknown tokens all get the same 404", func(t *testing.T) {
		var first string
		for _, tok := range []string{strings.Repeat("a", 43), o.OrderNumber + strings.Repeat("x", 30), o.TrackingToken[:42] + "_", "short"} {
			r := f.do("GET", "/api/orders/track/"+tok, "", nil)
			expectErr(t, r, 404, "not_found")
			if first == "" {
				first = r.Body.String()
			} else if r.Body.String() != first {
				t.Errorf("body %q differs from %q", r.Body, first)
			}
		}
	})
	t.Run("[ORD-06] the order number is not a token", func(t *testing.T) {
		expectErr(t, f.do("GET", "/api/orders/track/"+o.OrderNumber, "", nil), 404, "not_found")
	})
}

func TestLookupHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	o := f.order()
	post := func(body string) *httptest.ResponseRecorder { return f.do("POST", "/api/orders/lookup", body, nil) }

	t.Run("[ORD-10] number plus email returns the token", func(t *testing.T) {
		rec := post(`{"order_number":"` + o.OrderNumber + `","email":"budi@example.com"}`)
		if rec.Code != 200 {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
		if got := decodeJSON[struct {
			Token string `json:"tracking_token"`
		}](t, rec).Token; got != o.TrackingToken {
			t.Errorf("token = %q, want the order's token", got)
		}
	})
	t.Run("[ORD-10] number plus last four phone digits returns the token", func(t *testing.T) {
		rec := post(`{"order_number":"` + o.OrderNumber + `","phone_last4":"7890"}`)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), o.TrackingToken) {
			t.Fatalf("status %d %s", rec.Code, rec.Body)
		}
	})
	t.Run("[ORD-10] wrong email, wrong phone and unknown order give byte-identical 404s", func(t *testing.T) {
		bodies := map[string]string{}
		for name, req := range map[string]string{
			"wrong email":   `{"order_number":"` + o.OrderNumber + `","email":"other@example.com"}`,
			"wrong phone":   `{"order_number":"` + o.OrderNumber + `","phone_last4":"0000"}`,
			"unknown order": `{"order_number":"RST-261222-ZZZZ","email":"budi@example.com"}`,
		} {
			rec := post(req)
			expectErr(t, rec, 404, "not_found")
			bodies[name] = rec.Body.String()
		}
		if bodies["wrong email"] != bodies["wrong phone"] || bodies["wrong email"] != bodies["unknown order"] {
			t.Errorf("bodies differ: %v", bodies)
		}
	})
	t.Run("[ORD-10] giving both or neither of email and phone is a 400", func(t *testing.T) {
		expectErr(t, post(`{"order_number":"`+o.OrderNumber+`"}`), 400, "validation")
		expectErr(t, post(`{"order_number":"`+o.OrderNumber+`","email":"budi@example.com","phone_last4":"7890"}`), 400, "validation")
	})
}

func TestLookupRateLimitHTTP(t *testing.T) {
	clk := clock.NewFake(orderflowtest.T0)
	limits := httpserver.NewOrderLimits(clk, httpserver.OrderLimitsConfig{
		Order:  httpserver.LimitRule{Limit: 100, Window: time.Hour},
		Lookup: httpserver.LimitRule{Limit: 3, Window: time.Hour},
		Claim:  httpserver.LimitRule{Limit: 100, Window: time.Hour},
	})
	f := newFlowEnv(t, limits)
	o := f.order()
	body := `{"order_number":"` + o.OrderNumber + `","email":"nobody@example.com"}`
	ip := func(v string) map[string]string { return map[string]string{"X-Forwarded-For": v} }
	for range 3 {
		expectErr(t, f.do("POST", "/api/orders/lookup", body, ip("198.51.100.9")), 404, "not_found")
	}
	rec := f.do("POST", "/api/orders/lookup", body, ip("198.51.100.9"))
	expectErr(t, rec, 429, "rate_limited")
	if rec.Header().Get("Retry-After") != "3600" {
		t.Errorf("[ORD-10] Retry-After = %q, want 3600", rec.Header().Get("Retry-After"))
	}
	expectErr(t, f.do("POST", "/api/orders/lookup", body, ip("198.51.100.10")), 404, "not_found")
}

func TestClaimAndUndoHTTP(t *testing.T) {
	f := newFlowEnv(t, nil)
	o := f.order()
	claimURL := "/api/orders/track/" + o.TrackingToken + "/claim-payment"

	rec := f.do("POST", claimURL, `{"sender_name":"Budi S","transferred_at":"2026-12-22T09:30:00+07:00"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("[PAY-13] claim: %d %s", rec.Code, rec.Body)
	}
	v := decodeJSON[viewJSON](t, rec)
	if v.Status != "PAYMENT_REVIEW" || !v.Claim.CanUndo || v.Claim.CanClaim || v.Claim.ClaimCount != 1 || v.Claim.UndoDeadline == nil || !sameInstant(t, *v.Claim.UndoDeadline, "2026-12-22T10:03:00+07:00") {
		t.Errorf("[PAY-13] claimed view = %+v", v.Claim)
	}
	if !sameInstant(t, v.ExpiresAt, "2026-12-23T16:00:00+07:00") {
		t.Errorf("[PAY-15] expires_at = %s, want 2026-12-23T16:00:00+07:00 (+6h)", v.ExpiresAt)
	}

	t.Run("[PAY-13] a second claim while in review is claim_not_allowed", func(t *testing.T) {
		expectErr(t, f.do("POST", claimURL, ``, nil), 409, "claim_not_allowed")
	})
	t.Run("[PAY-17] undo returns the order to AWAITING_PAYMENT", func(t *testing.T) {
		rec := f.do("POST", claimURL+"/undo", ``, nil)
		if rec.Code != 200 {
			t.Fatalf("undo: %d %s", rec.Code, rec.Body)
		}
		if v := decodeJSON[viewJSON](t, rec); v.Status != "AWAITING_PAYMENT" || v.Claim.CanUndo || v.Claim.NextClaimAt == nil {
			t.Errorf("undone view = %s %+v", v.Status, v.Claim)
		}
	})
	t.Run("[PAY-17] a second undo is undo_not_allowed", func(t *testing.T) {
		expectErr(t, f.do("POST", claimURL+"/undo", ``, nil), 409, "undo_not_allowed")
	})
	t.Run("[PAY-14] claiming again right away is claim_too_soon", func(t *testing.T) {
		expectErr(t, f.do("POST", claimURL, ``, nil), 409, "claim_too_soon")
	})
	t.Run("[PAY-14] after three claims it is claim_limit", func(t *testing.T) {
		f.Clk.Advance(time.Hour)
		f.Exec(`UPDATE orders SET claim_count = 3 WHERE id = $1`, o.OrderID)
		expectErr(t, f.do("POST", claimURL, ``, nil), 409, "claim_limit")
	})
	t.Run("[PAY-13] unknown tokens are 404 for claim and undo", func(t *testing.T) {
		expectErr(t, f.do("POST", "/api/orders/track/"+strings.Repeat("z", 43)+"/claim-payment", ``, nil), 404, "not_found")
		expectErr(t, f.do("POST", "/api/orders/track/"+strings.Repeat("z", 43)+"/claim-payment/undo", ``, nil), 404, "not_found")
	})
	t.Run("[PAY-13] an over-long sender name is a 400", func(t *testing.T) {
		o2 := f.order()
		expectErr(t, f.do("POST", "/api/orders/track/"+o2.TrackingToken+"/claim-payment", `{"sender_name":"`+strings.Repeat("a", 101)+`"}`, nil), 400, "validation")
	})
	t.Run("[PAY-13] a claim on an unpaid, expired order answers 200 with the order still EXPIRED", func(t *testing.T) {
		o3 := f.order()
		f.Due(o3.OrderID)
		if _, err := f.Flow.ExpireDue(f.Ctx); err != nil {
			t.Fatal(err)
		}
		rec := f.do("POST", "/api/orders/track/"+o3.TrackingToken+"/claim-payment", ``, nil)
		if rec.Code != 200 || decodeJSON[viewJSON](t, rec).Status != "EXPIRED" {
			t.Errorf("status %d body %s", rec.Code, rec.Body)
		}
	})
}

func TestClaimRateLimitHTTP(t *testing.T) {
	clk := clock.NewFake(orderflowtest.T0)
	limits := httpserver.NewOrderLimits(clk, httpserver.OrderLimitsConfig{
		Order:  httpserver.LimitRule{Limit: 100, Window: time.Hour},
		Lookup: httpserver.LimitRule{Limit: 100, Window: time.Hour},
		Claim:  httpserver.LimitRule{Limit: 2, Window: time.Hour},
	})
	f := newFlowEnv(t, limits)
	o := f.order()
	url := "/api/orders/track/" + o.TrackingToken + "/claim-payment"
	ip := map[string]string{"X-Forwarded-For": "198.51.100.20"}
	if rec := f.do("POST", url, ``, ip); rec.Code != 200 {
		t.Fatalf("first claim: %d %s", rec.Code, rec.Body)
	}
	expectErr(t, f.do("POST", url, ``, ip), 409, "claim_not_allowed")
	expectErr(t, f.do("POST", url, ``, ip), 429, "rate_limited")
}

// sameInstant compares two RFC 3339 timestamps as instants, so the host time zone does not matter.
func sameInstant(t *testing.T, got, want string) bool {
	t.Helper()
	g, err1 := time.Parse(time.RFC3339, got)
	w, err2 := time.Parse(time.RFC3339, want)
	if err1 != nil || err2 != nil {
		t.Fatalf("parse %q / %q: %v %v", got, want, err1, err2)
	}
	return g.Equal(w)
}
