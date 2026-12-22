package checkout_test

import (
	"encoding/json"
	"reflect"
	"regexp"
	"testing"
	"time"

	"smallroastery/internal/checkout"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
)

var (
	numberRe = regexp.MustCompile(`^RST-261222-[23456789ABCDEFGHJKLMNPQRSTUVWXYZ]{4}$`)
	tokenRe  = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
)

func TestCreateOrder(t *testing.T) {
	f := newStockedFx(t)
	var res checkout.Result
	var row orderRow

	t.Run("[CHK-04][CHK-06][ORD-08] creates an order with server computed amounts", func(t *testing.T) {
		res = f.mustCreate(f.input())
		if res.Replayed {
			t.Fatal("first request reported as a replay")
		}
		if res.Status != orders.AwaitingPayment || res.SubtotalIDR != 210000 || res.DiscountIDR != 0 || res.ShippingCostIDR != 15000 {
			t.Fatalf("status=%s subtotal=%d discount=%d shipping=%d, want AWAITING_PAYMENT 210000 0 15000", res.Status, res.SubtotalIDR, res.DiscountIDR, res.ShippingCostIDR)
		}
		if res.UniqueCode < 101 || res.UniqueCode > 999 {
			t.Fatalf("unique code %d outside 101..999", res.UniqueCode)
		}
		if want := int64(225000 + res.UniqueCode); res.TransferAmountIDR != want {
			t.Fatalf("transfer = %d, want 225000 + code = %d", res.TransferAmountIDR, want)
		}
		if !res.ExpiresAt.Equal(t0.Add(24 * time.Hour)) {
			t.Fatalf("expires_at = %v, want %v", res.ExpiresAt, t0.Add(24*time.Hour))
		}
		if len(res.BankAccounts) != 1 || res.BankAccounts[0].AccountNumber != "1234567890" || res.BankAccounts[0].Bank != "BCA" {
			t.Fatalf("bank accounts = %+v", res.BankAccounts)
		}
		row = f.row(res.OrderNumber)
		if row.ID != res.OrderID || row.Token != res.TrackingToken || row.Transfer != res.TransferAmountIDR || row.Status != "AWAITING_PAYMENT" {
			t.Fatalf("result does not match the stored order: %+v vs %+v", res.Created, row)
		}
	})

	t.Run("[ORD-09] order number is {PREFIX}-{YYMMDD}-{4 chars from the 32 letter alphabet}", func(t *testing.T) {
		if !numberRe.MatchString(res.OrderNumber) {
			t.Fatalf("order number %q does not match %v", res.OrderNumber, numberRe)
		}
	})

	t.Run("[ORD-06] tracking token carries 256 bits as base64url and differs per order", func(t *testing.T) {
		if !tokenRe.MatchString(res.TrackingToken) {
			t.Fatalf("token %q is not 43 base64url characters", res.TrackingToken)
		}
		other := f.mustCreate(f.input())
		if other.TrackingToken == res.TrackingToken || other.OrderNumber == res.OrderNumber {
			t.Fatal("two orders share a token or number")
		}
	})

	t.Run("[CHK-02][CHK-03] stores normalized buyer data", func(t *testing.T) {
		if row.Name != "Budi Santoso" || row.Email != "budi@example.com" || row.EmailNorm != "budi@example.com" || row.Phone != "6281234567890" {
			t.Fatalf("buyer = %q %q %q %q", row.Name, row.Email, row.EmailNorm, row.Phone)
		}
		if row.Address != "Jl. Kopi No. 1, RT 02/RW 03" || row.Area != "FAKE-JKT-CILANDAK" || row.Postal != "12430" {
			t.Fatalf("address = %q %q %q", row.Address, row.Area, row.Postal)
		}
		alias := f.mustCreate(f.input(func(in *checkout.Input) { in.Email = " Budi.S+x@GMAIL.com "; in.Phone = "+62 813 1111 2222" }))
		a := f.row(alias.OrderNumber)
		if a.Email != "budi.s+x@gmail.com" || a.EmailNorm != "budis@gmail.com" || a.Phone != "6281311112222" {
			t.Fatalf("alias buyer = %q %q %q", a.Email, a.EmailNorm, a.Phone)
		}
	})

	t.Run("[ORD-08] item rows snapshot name, weight, unit price and line total", func(t *testing.T) {
		type item struct {
			Name   string
			Weight int
			Unit   int64
			Qty    int
			Line   int64
		}
		rows, err := f.pool.Query(f.ctx, `SELECT name_snapshot, weight_g_snapshot, unit_price_idr, quantity, line_total_idr
FROM order_items WHERE order_id = $1 ORDER BY weight_g_snapshot`, row.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []item
		for rows.Next() {
			var it item
			if err := rows.Scan(&it.Name, &it.Weight, &it.Unit, &it.Qty, &it.Line); err != nil {
				t.Fatal(err)
			}
			got = append(got, it)
		}
		want := []item{{"Gayo Honey", 100, 50000, 2, 100000}, {"Gayo Honey", 250, 110000, 1, 110000}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("items = %+v, want %+v", got, want)
		}
	})

	t.Run("[CHK-06][INV-10] reserves 450 g and records per item allocations", func(t *testing.T) {
		var reserved int
		if err := f.pool.QueryRow(f.ctx, `SELECT -SUM(available_delta_g) FROM stock_ledger WHERE order_id = $1 AND kind = 'reserve'`, row.ID).Scan(&reserved); err != nil {
			t.Fatal(err)
		}
		if reserved != 450 {
			t.Fatalf("reserved %d g, want 450", reserved)
		}
		got := map[int]int{} // item weight -> allocated grams
		rows, err := f.pool.Query(f.ctx, `SELECT i.weight_g_snapshot, a.grams FROM order_item_allocations a JOIN order_items i ON i.id = a.order_item_id WHERE i.order_id = $1`, row.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var w, g int
			if err := rows.Scan(&w, &g); err != nil {
				t.Fatal(err)
			}
			got[w] += g
		}
		if !reflect.DeepEqual(got, map[int]int{100: 200, 250: 250}) {
			t.Fatalf("allocations per item = %v, want {100: 200, 250: 250}", got)
		}
	})

	t.Run("[CAP-02] takes one slot per order on the Jakarta business date", func(t *testing.T) {
		if row.CapDate != "2026-12-22" {
			t.Fatalf("cap_date = %s", row.CapDate)
		}
		if n := f.counter("2026-12-22"); n != 3 { // the three orders of this test so far
			t.Fatalf("counter = %d, want 3", n)
		}
	})

	t.Run("[ORD-02] writes the creation log row", func(t *testing.T) {
		var n int
		var from *string
		var to, actor string
		err := f.pool.QueryRow(f.ctx, `SELECT count(*), min(from_status), min(to_status), min(actor) FROM order_status_logs WHERE order_id = $1`, row.ID).Scan(&n, &from, &to, &actor)
		if err != nil || n != 1 || from != nil || to != "AWAITING_PAYMENT" || actor != "BUYER" {
			t.Fatalf("log rows=%d from=%v to=%s actor=%s err=%v, want one NULL -> AWAITING_PAYMENT by BUYER", n, from, to, actor, err)
		}
	})

	t.Run("[SHP-16][SHP-03] est_ship_date, weight and class are stored", func(t *testing.T) {
		if row.EstShip != "2026-12-22" || res.EstShipDate.Format("2006-01-02") != "2026-12-22" {
			t.Fatalf("est_ship_date = %s / %s, want 2026-12-22 (before the 15:00 cut-off)", row.EstShip, res.EstShipDate.Format("2006-01-02"))
		}
		if row.WeightG != 550 || row.Class != "REGULAR" || row.DestLat != nil || row.DestLng != nil {
			t.Fatalf("weight=%d class=%s lat=%v lng=%v, want 550 REGULAR NULL NULL", row.WeightG, row.Class, row.DestLat, row.DestLng)
		}
	})

	t.Run("[SHP-03][SHP-04] provider gets coffee grams plus tare, origin and box dims", func(t *testing.T) {
		in := f.prov.last
		if in.OriginAreaID != "ORIGIN-1" || in.DestAreaID != "FAKE-JKT-CILANDAK" || in.WeightG != 550 || in.DestCoord != nil {
			t.Fatalf("rate input = %+v", in)
		}
		if in.Dims == nil || in.Dims.LengthCM != 20 || in.Dims.WidthCM != 15 || in.Dims.HeightCM != 10 {
			t.Fatalf("dims = %+v, want 20x15x10", in.Dims)
		}
	})

	t.Run("[SHP-04][SHP-07] shipping snapshot keeps origin and the chosen rate", func(t *testing.T) {
		var snap map[string]any
		if err := json.Unmarshal([]byte(row.Snapshot), &snap); err != nil {
			t.Fatal(err)
		}
		origin, _ := snap["origin"].(map[string]any)
		want := map[string]any{"courier": "JNE", "service": "REG", "class": "REGULAR", "cost_idr": float64(15000), "etd_text": "2 - 3 days", "is_fallback": false, "total_weight_g": float64(550)}
		for k, v := range want {
			if snap[k] != v {
				t.Fatalf("snapshot[%s] = %v, want %v (snapshot %s)", k, snap[k], v, row.Snapshot)
			}
		}
		if origin["area_id"] != "ORIGIN-1" || origin["address"] != "Jl. Roastery 1, Jakarta" {
			t.Fatalf("snapshot origin = %v", origin)
		}
	})

	t.Run("[NTF-01][NTF-07] email and admin alert are sent after commit with the final numbers", func(t *testing.T) {
		emails, alerts := f.ntf.counts()
		if emails != 3 || alerts != 3 {
			t.Fatalf("emails=%d alerts=%d, want 3 and 3 (three orders so far)", emails, alerts)
		}
		d := f.ntf.created[0]
		if d.OrderNumber != res.OrderNumber || d.CustomerName != "Budi Santoso" || d.Email != "budi@example.com" || d.Lang != "id" ||
			d.Subtotal != 210000 || d.Shipping != 15000 || d.Discount != 0 || d.TransferAmount != res.TransferAmountIDR || d.UniqueCode != int64(res.UniqueCode) {
			t.Fatalf("email data = %+v", d)
		}
		if d.TrackingURL != "https://shop.test/id/order/"+res.TrackingToken {
			t.Fatalf("tracking url = %q", d.TrackingURL)
		}
		if d.Bank.Bank != "BCA" || d.Bank.Number != "1234567890" || d.Bank.Holder != "PT Kopi Sangrai" || !d.ExpiresAt.Equal(res.ExpiresAt) {
			t.Fatalf("bank/expiry = %+v %v", d.Bank, d.ExpiresAt)
		}
		if len(d.Items) != 2 || d.Items[0].Name != "Gayo Honey" || d.Items[0].Qty != 2 || d.Items[0].UnitPrice != 50000 || d.Items[0].LineTotal != 100000 ||
			d.Items[0].RoastDate == nil || d.Items[0].RoastDate.Format("2006-01-02") != "2026-12-20" {
			t.Fatalf("items = %+v", d.Items)
		}
	})
}

func TestE10PricesComeFromTheServer(t *testing.T) {
	f := newStockedFx(t)
	if _, err := f.pool.Exec(f.ctx, `UPDATE product_variants SET price_idr = 60000 WHERE id = $1`, f.v100); err != nil {
		t.Fatal(err)
	}
	res := f.mustCreate(f.input())
	if res.SubtotalIDR != 230000 {
		t.Fatalf("[E-10][CHK-04] subtotal = %d, want 2 x 60000 + 110000 = 230000 (current database price)", res.SubtotalIDR)
	}
	if res.ShippingCostIDR != 15000 {
		t.Fatalf("[E-10] shipping = %d, want the provider rate 15000", res.ShippingCostIDR)
	}
}

func TestE12SettingsChangeDoesNotTouchOldOrders(t *testing.T) {
	f := newStockedFx(t)
	res := f.mustCreate(f.input())
	before := f.row(res.OrderNumber)
	f.update(settings.Patch{
		Origin: &settings.Origin{AreaID: "ORIGIN-2", Address: "Jl. Baru 9"}, PackagingTareG: ptr(900), PaymentTTLHours: ptr(48),
		BankAccounts: &[]settings.BankAccount{{Bank: "BNI", AccountNumber: "99999999", AccountName: "Lain"}},
	})
	if _, err := f.pool.Exec(f.ctx, `UPDATE product_variants SET price_idr = 1 WHERE id = $1`, f.v100); err != nil {
		t.Fatal(err)
	}
	after := f.row(res.OrderNumber)
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("[E-12] stored order changed after settings and price edits:\nbefore %+v\nafter  %+v", before, after)
	}
	var snap struct {
		Origin struct {
			AreaID string `json:"area_id"`
		}
	}
	if err := json.Unmarshal([]byte(after.Snapshot), &snap); err != nil || snap.Origin.AreaID != "ORIGIN-1" {
		t.Fatalf("[SHP-07] snapshot origin = %q (%v), want ORIGIN-1", snap.Origin.AreaID, err)
	}
	next := f.mustCreate(f.input())
	if !next.ExpiresAt.Equal(t0.Add(48*time.Hour)) || f.row(next.OrderNumber).WeightG != 1350 {
		t.Fatalf("[PAY-05][SHP-03] new order must use the new settings: expires %v weight %d, want +48h and 1350 g", next.ExpiresAt, f.row(next.OrderNumber).WeightG)
	}
}

func TestBusinessDateIsJakarta(t *testing.T) {
	f := newStockedFx(t)
	f.clk.Set(time.Date(2026, 12, 22, 18, 30, 0, 0, time.UTC)) // 01:30 on 2026-12-23 in Jakarta
	res := f.mustCreate(f.input())
	row := f.row(res.OrderNumber)
	if row.CapDate != "2026-12-23" || f.counter("2026-12-23") != 1 || f.counter("2026-12-22") != 0 {
		t.Fatalf("[CAP-02] cap_date=%s counter(23)=%d counter(22)=%d, want the Jakarta date 2026-12-23 only", row.CapDate, f.counter("2026-12-23"), f.counter("2026-12-22"))
	}
	if res.OrderNumber[:11] != "RST-261223-" {
		t.Fatalf("[ORD-09] order number %s should carry the Jakarta date 261223", res.OrderNumber)
	}
}

func TestPaymentTTLSetting(t *testing.T) {
	f := newStockedFx(t)
	if res := f.mustCreate(f.input()); !res.ExpiresAt.Equal(t0.Add(24 * time.Hour)) {
		t.Fatalf("[PAY-05] default expiry %v, want +24h", res.ExpiresAt)
	}
	f.update(settings.Patch{PaymentTTLHours: ptr(2)})
	if res := f.mustCreate(f.input()); !res.ExpiresAt.Equal(t0.Add(2 * time.Hour)) {
		t.Fatalf("[PAY-05] expiry %v, want +2h from payment_ttl_hours", res.ExpiresAt)
	}
}

func instant(in *checkout.Input) {
	in.Courier, in.Service, in.Class = "Gojek", "Instant", "INSTANT"
	in.DestLat, in.DestLng = ptr(-6.2), ptr(106.8)
}

func TestEstShipDate(t *testing.T) {
	cases := []struct {
		name string
		now  time.Time
		mod  func(*checkout.Input)
		want string
	}{
		{"[SHP-16] regular before the 15:00 cut-off ships today", time.Date(2026, 12, 22, 7, 0, 0, 0, time.UTC), nil, "2026-12-22"},
		{"[SHP-16] regular after the cut-off ships the next ship day", time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC), nil, "2026-12-23"},
		{"[E-16][SHP-11] instant inside the 08:00-14:00 window ships today", time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC), instant, "2026-12-22"},
		{"[E-16][SHP-11] instant after the window ships the next ship day", time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC), instant, "2026-12-23"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newStockedFx(t)
			f.clk.Set(c.now)
			res := f.mustCreate(f.input(c.mod))
			if got := res.EstShipDate.Format("2006-01-02"); got != c.want || f.row(res.OrderNumber).EstShip != c.want {
				t.Fatalf("est_ship_date = %s / %s, want %s", got, f.row(res.OrderNumber).EstShip, c.want)
			}
		})
	}
}

func TestOrderNumbersAndTokensAreUnique(t *testing.T) {
	f := newStockedFx(t)
	seenN, seenT := map[string]bool{}, map[string]bool{}
	for range 12 {
		r := f.mustCreate(f.input(func(in *checkout.Input) { in.Items = []checkout.Item{{VariantID: f.v100, Qty: 1}} }))
		if seenN[r.OrderNumber] || seenT[r.TrackingToken] {
			t.Fatalf("[ORD-09][ORD-06] duplicate number or token: %s", r.OrderNumber)
		}
		seenN[r.OrderNumber], seenT[r.TrackingToken] = true, true
	}
}

func TestOrderEmailCarriesPirtAndNetWeight(t *testing.T) {
	f := newStockedFx(t)
	f.mustCreate(f.input())
	if got := f.ntf.created[0]; got.PirtNumber != "" {
		t.Fatalf("[NFR-08] PIRT = %q with no setting, want empty", got.PirtNumber)
	}
	f.update(settings.Patch{PirtNumber: ptr("P-IRT 2093374010001-27")})
	f.mustCreate(f.input())
	d := f.ntf.created[1]
	if d.PirtNumber != "P-IRT 2093374010001-27" {
		t.Fatalf("[NFR-08] PIRT = %q, want the store setting", d.PirtNumber)
	}
	if len(d.Items) != 2 || d.Items[0].WeightG != 100 || d.Items[1].WeightG != 250 {
		t.Fatalf("[NFR-08] item weights = %+v, want 100 g and 250 g", d.Items)
	}
}
