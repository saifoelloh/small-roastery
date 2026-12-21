package httpserver_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/captcha"
	"smallroastery/internal/catalog"
	"smallroastery/internal/checkout"
	"smallroastery/internal/clock"
	"smallroastery/internal/discount"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/inventory"
	"smallroastery/internal/notify"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
	"smallroastery/internal/testutil"
)

// oenv is the order endpoint wired to real services on a migrated database and the fake shipping provider.
type oenv struct {
	pool       *pgxpool.Pool
	h          http.Handler
	set        *settings.Service
	disc       *discount.Service
	clk        *clock.Fake
	v100, v200 uuid.UUID
	product    uuid.UUID
	seq        int
}

var ot0 = time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC) // 10:00 Tuesday in Jakarta

func newOrderEnv(t *testing.T, limits *httpserver.OrderLimits) *oenv {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(ot0)
	set := settings.NewService(pool, clk)
	if _, err := set.Update(t.Context(), "t", settings.Patch{
		Origin:        &settings.Origin{AreaID: "FAKE-JKT-CILANDAK", Address: "Jl. Kopi 1, Cilandak"},
		BankAccounts:  &[]settings.BankAccount{{Bank: "BCA", AccountNumber: "1234567890", AccountName: "PT Kopi Sangrai"}},
		DailyOrderCap: ptr(50),
	}); err != nil {
		t.Fatal(err)
	}
	inv := inventory.New(pool, clk, inventory.Config{})
	disc := discount.NewService(pool, clk)
	prov, err := shipping.NewFakeProvider()
	if err != nil {
		t.Fatal(err)
	}
	cache := shipping.NewMemoryCache(clk)
	cat := catalog.NewService(pool, clk, catalog.NoStock{})
	svc, err := checkout.New(checkout.Deps{
		Pool: pool, Clock: clk, Settings: set, Inventory: inv, Discount: disc, Orders: orders.NewService(clk), Provider: prov,
		RateCache: cache, Captcha: captcha.NewFakeVerifier(),
		Notifier: notify.NewNotifier(notify.NewFakeMailer(), notify.NewFakeAlerter(), notify.NewMemoryOutbox(), "admin@x.id"),
	})
	if err != nil {
		t.Fatal(err)
	}
	e := &oenv{pool: pool, set: set, disc: disc, clk: clk}
	e.h = httpserver.New(httpserver.Deps{
		Catalog: cat, Settings: set, Inventory: inv, ShippingProvider: prov, RateCache: cache, Clock: clk, Checkout: svc,
		Captcha: captcha.NewFakeVerifier(), OrderLimits: limits, TrustProxy: true,
	})
	p, err := cat.CreateProduct(t.Context(), catalog.Fields{
		Slug: "guji", Name: "Guji", Type: "FILTER", Series: "DAILY", Origin: "Guji", Process: "Washed", RoastLevel: "Light", TastingNotes: "Jasmine", IsActive: true,
	}, []catalog.VariantInput{{WeightG: 100, PriceIDR: 65000}, {WeightG: 200, PriceIDR: 120000}})
	if err != nil {
		t.Fatal(err)
	}
	e.product = p.ID
	for _, v := range p.Variants {
		if v.WeightG == 100 {
			e.v100 = v.ID
		} else {
			e.v200 = v.ID
		}
	}
	lot, err := inv.CreateLot(t.Context(), "t", inventory.LotInput{Supplier: "S", WeightG: 5000, PricePerKgIDR: 100000, ReceivedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	b, err := inv.PlanBatch(t.Context(), "t", inventory.BatchPlan{LotID: lot.ID, ProductID: p.ID, GreenG: 4000, PlannedFor: time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := inv.CompleteBatch(t.Context(), "t", b.ID, 1000, time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	return e
}

func ptr[T any](v T) *T { return &v }

func (e *oenv) post(body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/orders", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *oenv) key() map[string]string {
	e.seq++
	return map[string]string{"Idempotency-Key": fmt.Sprintf("http-test-key-%08d", e.seq)}
}

// rate fetches the first regular rate the storefront would show for the cart, through the public rates endpoint.
func (e *oenv) rate(t *testing.T, items string) (courier, service string, cost int64) {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/shipping/rates", strings.NewReader(fmt.Sprintf(`{"destination_area_id":"FAKE-JKT-TEBET","items":[%s]}`, items)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("rates: %d %s", rec.Code, rec.Body)
	}
	var r struct {
		Rates []struct {
			Courier, Service, Class string
			CostIDR                 int64 `json:"cost_idr"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	for _, x := range r.Rates {
		if x.Class == "REGULAR" {
			return x.Courier, x.Service, x.CostIDR
		}
	}
	t.Fatal("no regular rate")
	return
}

func (e *oenv) body(courier, service string, extra string) string {
	return fmt.Sprintf(`{"items":[{"variant_id":%q,"qty":2},{"variant_id":%q,"qty":1}],
"customer":{"name":"Budi Santoso","phone":"081234567890","email":"budi@example.com"},
"address":{"text":"Jl. Kopi No. 1, RT 02/RW 03","postal_code":"12810","destination_area_id":"FAKE-JKT-TEBET"},
"shipping":{"courier":%q,"service":%q,"class":"REGULAR"},
"captcha_token":"dev-ok"%s}`, e.v100, e.v200, courier, service, extra)
}

type orderBody struct {
	TrackingToken     string `json:"tracking_token"`
	OrderNumber       string `json:"order_number"`
	Status            string `json:"status"`
	SubtotalIDR       int64  `json:"subtotal_idr"`
	DiscountIDR       int64  `json:"discount_idr"`
	ShippingCostIDR   int64  `json:"shipping_cost_idr"`
	UniqueCode        int    `json:"unique_code"`
	TransferAmountIDR int64  `json:"transfer_amount_idr"`
	BankAccounts      []struct {
		Bank          string `json:"bank"`
		AccountNumber string `json:"account_number"`
		AccountName   string `json:"account_name"`
	} `json:"bank_accounts"`
	ExpiresAt   string `json:"expires_at"`
	EstShipDate string `json:"est_ship_date"`
}

type errBody struct {
	Code          string `json:"code"`
	Message       string `json:"message"`
	VoucherReason string `json:"voucher_reason"`
	Shortages     []struct {
		ProductID    string `json:"product_id"`
		VariantID    string `json:"variant_id"`
		ProductName  string `json:"product_name"`
		WeightG      int    `json:"weight_g"`
		RequestedQty int    `json:"requested_qty"`
		AvailableQty int    `json:"available_qty"`
	} `json:"shortages"`
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	return v
}

func expectErr(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) errBody {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type %q", ct)
	}
	b := decodeJSON[errBody](t, rec)
	if b.Code != code || b.Message == "" {
		t.Fatalf("error = %+v, want code %q with a message", b, code)
	}
	return b
}

func TestCreateOrderHTTP(t *testing.T) {
	e := newOrderEnv(t, nil)
	courier, service, cost := e.rate(t, fmt.Sprintf(`{"variant_id":%q,"qty":2},{"variant_id":%q,"qty":1}`, e.v100, e.v200))
	body := e.body(courier, service, "")
	hdr := e.key()

	var first orderBody
	t.Run("[CHK-04][CHK-05] 201 with the order, amounts computed by the server", func(t *testing.T) {
		rec := e.post(body, hdr)
		if rec.Code != 201 {
			t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
		}
		first = decodeJSON[orderBody](t, rec)
		if first.Status != "AWAITING_PAYMENT" || first.SubtotalIDR != 250000 || first.DiscountIDR != 0 || first.ShippingCostIDR != cost || cost <= 0 {
			t.Fatalf("order = %+v (rate cost %d), want subtotal 2 x 65000 + 120000 = 250000", first, cost)
		}
		if first.UniqueCode < 101 || first.UniqueCode > 999 || first.TransferAmountIDR != 250000+cost+int64(first.UniqueCode) {
			t.Fatalf("code=%d transfer=%d", first.UniqueCode, first.TransferAmountIDR)
		}
		if !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(first.TrackingToken) || !regexp.MustCompile(`^RST-261222-[A-Z2-9]{4}$`).MatchString(first.OrderNumber) {
			t.Fatalf("token %q number %q", first.TrackingToken, first.OrderNumber)
		}
		if len(first.BankAccounts) != 1 || first.BankAccounts[0].AccountNumber != "1234567890" || first.BankAccounts[0].AccountName != "PT Kopi Sangrai" {
			t.Fatalf("bank accounts = %+v", first.BankAccounts)
		}
		if first.ExpiresAt != "2026-12-23T03:00:00Z" || first.EstShipDate != "2026-12-22" {
			t.Fatalf("expires_at=%s est_ship_date=%s", first.ExpiresAt, first.EstShipDate)
		}
	})

	t.Run("[CHK-05][E-04] the same key and body answers 200 with the same order", func(t *testing.T) {
		rec := e.post(body, hdr)
		if rec.Code != 200 {
			t.Fatalf("replay status = %d, body %s", rec.Code, rec.Body)
		}
		if again := decodeJSON[orderBody](t, rec); again.OrderNumber != first.OrderNumber || again.TrackingToken != first.TrackingToken || again.TransferAmountIDR != first.TransferAmountIDR {
			t.Fatalf("replay = %+v, first = %+v", again, first)
		}
		var n int
		if err := e.pool.QueryRow(t.Context(), `SELECT count(*) FROM orders`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("orders = %d (%v), want 1", n, err)
		}
	})

	t.Run("[CHK-05] the same key with another body is 409 idempotency_conflict", func(t *testing.T) {
		other := strings.Replace(body, `"qty":2`, `"qty":3`, 1)
		expectErr(t, e.post(other, hdr), 409, "idempotency_conflict")
	})

	t.Run("[E-10][CHK-04] prices, shipping cost and discount sent by the client are ignored", func(t *testing.T) {
		tampered := e.body(courier, service, `,"subtotal_idr":1,"shipping_cost_idr":1,"discount_idr":249999,"transfer_amount_idr":2,"unique_code":1,"total":3`)
		tampered = strings.Replace(tampered, `"qty":1}`, `"qty":1,"unit_price_idr":1,"price_idr":1}`, 1)
		tampered = strings.Replace(tampered, `"class":"REGULAR"`, `"class":"REGULAR","cost_idr":1`, 1)
		rec := e.post(tampered, e.key())
		if rec.Code != 201 {
			t.Fatalf("status = %d, body %s", rec.Code, rec.Body)
		}
		got := decodeJSON[orderBody](t, rec)
		if got.SubtotalIDR != 250000 || got.DiscountIDR != 0 || got.ShippingCostIDR != cost || got.UniqueCode < 101 {
			t.Fatalf("order = %+v, the client numbers must not matter", got)
		}
	})
}

func TestCreateOrderHTTPErrors(t *testing.T) {
	e := newOrderEnv(t, nil)
	courier, service, _ := e.rate(t, fmt.Sprintf(`{"variant_id":%q,"qty":2},{"variant_id":%q,"qty":1}`, e.v100, e.v200))
	good := e.body(courier, service, "")

	t.Run("[CHK-02] 400 validation for a bad field, malformed JSON and a missing key", func(t *testing.T) {
		bad := strings.Replace(good, `"phone":"081234567890"`, `"phone":"0211234567"`, 1)
		expectErr(t, e.post(bad, e.key()), 400, "validation")
		if rec := e.post(`{not json`, e.key()); rec.Code != 400 {
			t.Fatalf("malformed JSON: %d", rec.Code)
		}
		if rec := e.post(good, nil); rec.Code != 400 {
			t.Fatalf("missing Idempotency-Key: %d", rec.Code)
		}
		short := e.post(good, map[string]string{"Idempotency-Key": "short"})
		expectErr(t, short, 400, "validation")
	})

	t.Run("[CHK-08] 403 captcha_failed", func(t *testing.T) {
		rec := e.post(strings.Replace(good, `"dev-ok"`, `"forged"`, 1), e.key())
		expectErr(t, rec, 403, "captcha_failed")
		expectErr(t, e.post(strings.Replace(good, `"captcha_token":"dev-ok"`, `"captcha_token":""`, 1), e.key()), 403, "captcha_failed")
	})

	t.Run("[SHP-04] 422 shipping_unavailable for a rate that was not offered", func(t *testing.T) {
		expectErr(t, e.post(e.body("Nobody", "Nothing", ""), e.key()), 422, "shipping_unavailable")
	})

	t.Run("[DSC-03] 422 voucher_invalid carries the reason", func(t *testing.T) {
		b := expectErr(t, e.post(e.body(courier, service, `,"voucher_code":"NOSUCH"`), e.key()), 422, "voucher_invalid")
		if b.VoucherReason != "not_found" {
			t.Fatalf("voucher_reason = %q, want not_found", b.VoucherReason)
		}
	})

	t.Run("[CHK-06] 409 out_of_stock lists the short lines", func(t *testing.T) {
		big := strings.Replace(good, `"qty":2`, `"qty":20`, 1) // 2000 g + 200 g of 1000 g
		b := expectErr(t, e.post(big, e.key()), 409, "out_of_stock")
		if len(b.Shortages) != 2 {
			t.Fatalf("shortages = %+v", b.Shortages)
		}
		for _, s := range b.Shortages {
			if s.ProductID != e.product.String() || s.ProductName != "Guji" || s.VariantID == "" {
				t.Fatalf("shortage = %+v", s)
			}
			if s.WeightG == 100 && (s.RequestedQty != 20 || s.AvailableQty != 10) || s.WeightG == 200 && (s.RequestedQty != 1 || s.AvailableQty != 5) {
				t.Fatalf("shortage quantities = %+v", s)
			}
		}
	})

	t.Run("[CAP-03] 409 daily_cap_full", func(t *testing.T) {
		if _, err := e.set.Update(t.Context(), "t", settings.Patch{DailyOrderCap: ptr(1)}); err != nil {
			t.Fatal(err)
		}
		if rec := e.post(good, e.key()); rec.Code != 201 {
			t.Fatalf("first order: %d %s", rec.Code, rec.Body)
		}
		b := expectErr(t, e.post(good, e.key()), 409, "daily_cap_full")
		if !strings.Contains(b.Message, "kuota hari ini penuh") {
			t.Fatalf("message = %q", b.Message)
		}
	})

	t.Run("[CHK-09] 409 store_closed", func(t *testing.T) {
		if _, err := e.set.Update(t.Context(), "t", settings.Patch{StoreOpen: ptr(false)}); err != nil {
			t.Fatal(err)
		}
		expectErr(t, e.post(good, e.key()), 409, "store_closed")
	})

	t.Run("[PAY-03] 503 unique_code_exhausted", func(t *testing.T) {
		e2 := newOrderEnv(t, nil)
		c, s, _ := e2.rate(t, fmt.Sprintf(`{"variant_id":%q,"qty":2},{"variant_id":%q,"qty":1}`, e2.v100, e2.v200))
		if _, err := e2.set.Update(t.Context(), "t", settings.Patch{UniqueCodeRange: &settings.UniqueCodeRange{Min: 101, Max: 101, ExtendedMin: 1001, ExtendedMax: 1001}}); err != nil {
			t.Fatal(err)
		}
		b := e2.body(c, s, "")
		small := strings.Replace(b, `"qty":2`, `"qty":1`, 1)
		for range 2 {
			if rec := e2.post(small, e2.key()); rec.Code != 201 {
				t.Fatalf("setup order: %d %s", rec.Code, rec.Body)
			}
		}
		expectErr(t, e2.post(small, e2.key()), 503, "unique_code_exhausted")
	})
}

func TestCreateOrderRateLimit(t *testing.T) {
	clk := clock.NewFake(ot0)
	limits := httpserver.NewOrderLimits(clk, httpserver.OrderLimitsConfig{
		Order:  httpserver.LimitRule{Limit: 2, Window: time.Hour},
		Lookup: httpserver.LimitRule{Limit: 5, Window: time.Hour},
		Claim:  httpserver.LimitRule{Limit: 5, Window: time.Hour},
	})
	e := newOrderEnv(t, limits)
	courier, service, _ := e.rate(t, fmt.Sprintf(`{"variant_id":%q,"qty":1}`, e.v100))
	small := strings.Replace(e.body(courier, service, ""), `"qty":2`, `"qty":1`, 1)
	ip := func(v string) map[string]string { h := e.key(); h["X-Forwarded-For"] = v; return h }

	for i := range 2 {
		if rec := e.post(small, ip("198.51.100.1")); rec.Code != 201 {
			t.Fatalf("request %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	rec := e.post(small, ip("198.51.100.1"))
	expectErr(t, rec, 429, "rate_limited")
	if rec.Header().Get("Retry-After") != "3600" {
		t.Fatalf("[CHK-08] Retry-After = %q, want 3600", rec.Header().Get("Retry-After"))
	}
	if rec := e.post(small, ip("198.51.100.2")); rec.Code != 201 {
		t.Fatalf("[CHK-08] another IP was limited too: %d %s", rec.Code, rec.Body)
	}
}
