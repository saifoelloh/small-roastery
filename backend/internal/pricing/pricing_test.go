package pricing

import (
	"errors"
	"math"
	"testing"

	"pgregory.net/rapid"
)

func TestSubtotal(t *testing.T) {
	t.Run("[DSC-06] table", func(t *testing.T) {
		cases := []struct {
			name  string
			lines []Line
			want  int64
		}{
			{"empty", nil, 0},
			{"single", []Line{{85000, 1}}, 85000},
			{"multi lines", []Line{{85000, 2}, {150000, 3}}, 620000},
			{"free item", []Line{{0, 5}}, 0},
			{"one rupiah", []Line{{1, 1}}, 1},
			{"large exact", []Line{{math.MaxInt64 / 2, 2}}, math.MaxInt64 - 1},
			{"max exactly", []Line{{math.MaxInt64, 1}}, math.MaxInt64},
			{"sum reaches max", []Line{{math.MaxInt64 - 5, 1}, {5, 1}}, math.MaxInt64},
		}
		for _, c := range cases {
			got, err := Subtotal(c.lines)
			if err != nil || got != c.want {
				t.Errorf("%s: got %d, %v; want %d", c.name, got, err, c.want)
			}
		}
	})
	t.Run("[DSC-06] invalid", func(t *testing.T) {
		cases := []struct {
			name  string
			lines []Line
		}{
			{"qty zero", []Line{{1000, 0}}},
			{"qty negative", []Line{{1000, -1}}},
			{"price negative", []Line{{-1, 1}}},
			{"bad line after good", []Line{{1000, 1}, {1000, 0}}},
			{"mul overflow", []Line{{math.MaxInt64/2 + 1, 2}}},
			{"mul overflow big qty", []Line{{math.MaxInt64, 2}}},
			{"mul wraps to zero", []Line{{1 << 32, 1 << 32}}},
			{"sum overflow", []Line{{math.MaxInt64, 1}, {1, 1}}},
			{"sum overflow two lines", []Line{{math.MaxInt64/2 + 1, 1}, {math.MaxInt64/2 + 1, 1}}},
		}
		for _, c := range cases {
			if _, err := Subtotal(c.lines); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: err = %v, want ErrInvalid", c.name, err)
			}
		}
	})
}

func TestDiscount(t *testing.T) {
	pct := func(p, max int64) DiscountParams {
		return DiscountParams{Kind: DiscountPercent, Percent: p, MaxDiscountIDR: max}
	}
	fixed := func(v int64) DiscountParams { return DiscountParams{Kind: DiscountFixed, ValueIDR: v} }
	ship := func(v int64) DiscountParams { return DiscountParams{Kind: DiscountShipping, ValueIDR: v} }

	t.Run("[DSC-06] table", func(t *testing.T) {
		cases := []struct {
			name           string
			p              DiscountParams
			subtotal, ship int64
			want           int64
		}{
			{"percent exact", pct(10, 0), 100000, 0, 10000},
			{"percent floors", pct(10, 0), 99999, 0, 9999},
			{"percent floors tiny", pct(10, 0), 9, 0, 0},
			{"percent 1 floor", pct(1, 0), 199, 0, 1},
			{"percent 33 floor", pct(33, 0), 1000, 0, 330},
			{"percent 15 floor frac", pct(15, 0), 1001, 0, 150},
			{"percent 100", pct(100, 0), 85000, 0, 85000},
			{"percent zero subtotal", pct(50, 0), 0, 0, 0},
			{"percent cap applies", pct(50, 20000), 100000, 0, 20000},
			{"percent cap equal", pct(20, 20000), 100000, 0, 20000},
			{"percent below cap", pct(10, 20000), 100000, 0, 10000},
			{"percent cap above subtotal", pct(100, 500000), 85000, 0, 85000},
			{"percent no cap when zero", pct(50, 0), 1000000, 0, 500000},
			{"percent ignores shipping", pct(10, 0), 100000, 50000, 10000},
			{"percent huge no overflow", pct(99, 0), math.MaxInt64, 0, 9132*0 + hugeFloor(99)},
			{"fixed below subtotal", fixed(10000), 85000, 0, 10000},
			{"fixed equals subtotal", fixed(85000), 85000, 0, 85000},
			{"fixed above subtotal", fixed(100000), 85000, 0, 85000},
			{"fixed zero subtotal", fixed(5000), 0, 0, 0},
			{"fixed ignores shipping", fixed(10000), 85000, 5000, 10000},
			{"fixed one over", fixed(86), 85, 0, 85},
			{"shipping below cost", ship(10000), 85000, 20000, 10000},
			{"shipping equals cost", ship(20000), 85000, 20000, 20000},
			{"shipping above cost", ship(50000), 85000, 20000, 20000},
			{"shipping free cost", ship(50000), 85000, 0, 0},
			{"shipping ignores subtotal", ship(50000), 1000, 40000, 40000},
		}
		for _, c := range cases {
			got, err := Discount(c.p, c.subtotal, c.ship)
			if err != nil || got != c.want {
				t.Errorf("%s: got %d, %v; want %d", c.name, got, err, c.want)
			}
		}
	})

	t.Run("[DSC-06] invalid", func(t *testing.T) {
		cases := []struct {
			name           string
			p              DiscountParams
			subtotal, ship int64
		}{
			{"unknown kind", DiscountParams{Kind: "BOGUS"}, 1000, 0},
			{"empty kind", DiscountParams{}, 1000, 0},
			{"percent zero", pct(0, 0), 1000, 0},
			{"percent negative", pct(-5, 0), 1000, 0},
			{"percent 101", pct(101, 0), 1000, 0},
			{"cap negative", pct(10, -1), 1000, 0},
			{"fixed negative", fixed(-1), 1000, 0},
			{"shipping negative", ship(-1), 1000, 100},
			{"subtotal negative", fixed(1), -1, 0},
			{"shipping cost negative", ship(1), 1000, -1},
		}
		for _, c := range cases {
			if _, err := Discount(c.p, c.subtotal, c.ship); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: err = %v, want ErrInvalid", c.name, err)
			}
		}
	})
}

// hugeFloor is floor(MaxInt64*p/100) computed with big-free exact math.
func hugeFloor(p int64) int64 {
	// MaxInt64 = 9223372036854775807; value*p/100 with p=99.
	// 9223372036854775807*99 = 913113831648622804893 -> /100 = 9131138316486228048
	if p != 99 {
		panic("unsupported")
	}
	return 9131138316486228048
}

func TestRoundUpInstantRate(t *testing.T) {
	t.Run("[SHP-14] table", func(t *testing.T) {
		cases := []struct{ cost, rounding, want int64 }{
			{15500, 1000, 16000},
			{16000, 1000, 16000},
			{15001, 1000, 16000},
			{15999, 1000, 16000},
			{1, 1000, 1000},
			{0, 1000, 0},
			{15500, 0, 15500},
			{15500, -1000, 15500},
			{15500, 1, 15500},
			{15500, 500, 15500},
			{15501, 500, 16000},
			{math.MaxInt64, 1000, math.MaxInt64},
			{math.MaxInt64 - 3, 7, math.MaxInt64}, // MaxInt64 % 7 == 0: rounding up lands exactly on the max
		}
		for _, c := range cases {
			if got := RoundUpInstantRate(c.cost, c.rounding); got != c.want {
				t.Errorf("cost=%d rounding=%d: got %d want %d", c.cost, c.rounding, got, c.want)
			}
		}
	})
}

func TestTransferAmount(t *testing.T) {
	t.Run("[PAY-01] table", func(t *testing.T) {
		cases := []struct {
			name                        string
			sub, disc, ship, code, want int64
		}{
			{"basic", 200000, 20000, 15000, 123, 195123},
			{"no discount", 85000, 0, 10000, 101, 95101},
			{"discount equals subtotal", 85000, 85000, 10000, 999, 10999},
			{"free shipping order", 85000, 0, 0, 500, 85500},
			{"all zero", 0, 0, 0, 0, 0},
			{"shipping discount over subtotal", 1000, 20000, 20000, 101, 1101},
			{"max exact", math.MaxInt64 - 1000, 0, 900, 100, math.MaxInt64},
		}
		for _, c := range cases {
			got, err := TransferAmount(c.sub, c.disc, c.ship, c.code)
			if err != nil || got != c.want {
				t.Errorf("%s: got %d, %v; want %d", c.name, got, err, c.want)
			}
		}
	})
	t.Run("[PAY-01] invalid", func(t *testing.T) {
		cases := []struct {
			name                  string
			sub, disc, ship, code int64
		}{
			{"negative subtotal", -1, 0, 0, 0},
			{"negative discount", 100, -1, 0, 0},
			{"negative shipping", 100, 0, -1, 0},
			{"negative code", 100, 0, 0, -1},
			{"discount over subtotal plus shipping", 100, 111, 10, 0},
			{"overflow", math.MaxInt64, 0, 1, 0},
			{"overflow by code", math.MaxInt64, 0, 0, 1},
			{"overflow ship+code", 1, 0, math.MaxInt64, 0},
		}
		for _, c := range cases {
			if _, err := TransferAmount(c.sub, c.disc, c.ship, c.code); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: err = %v, want ErrInvalid", c.name, err)
			}
		}
	})
	t.Run("[PAY-01] breakdown", func(t *testing.T) {
		b, err := ComputeBreakdown(200000, 20000, 15000, 123)
		want := Breakdown{Subtotal: 200000, Discount: 20000, Shipping: 15000, Base: 195000, UniqueCode: 123, Transfer: 195123}
		if err != nil || b != want {
			t.Fatalf("got %+v, %v; want %+v", b, err, want)
		}
		if _, err := ComputeBreakdown(-1, 0, 0, 0); !errors.Is(err, ErrInvalid) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("[PAY-16] same cart different code differs", func(t *testing.T) {
		a, _ := TransferAmount(100000, 0, 10000, 101)
		b, _ := TransferAmount(100000, 0, 10000, 102)
		if a == b {
			t.Fatal("equal transfer amounts")
		}
	})
}

func TestTotalWeight(t *testing.T) {
	t.Run("[SHP-03] table", func(t *testing.T) {
		cases := []struct {
			name  string
			grams []int64
			tare  int64
			want  int64
		}{
			{"one line", []int64{200}, 50, 250},
			{"multi", []int64{200, 300, 100}, 50, 650},
			{"no tare", []int64{200}, 0, 200},
			{"empty", nil, 50, 50},
			{"max exact", []int64{math.MaxInt64 - 5}, 5, math.MaxInt64},
		}
		for _, c := range cases {
			got, err := TotalWeight(c.grams, c.tare)
			if err != nil || got != c.want {
				t.Errorf("%s: got %d, %v; want %d", c.name, got, err, c.want)
			}
		}
	})
	t.Run("[SHP-03] invalid", func(t *testing.T) {
		cases := []struct {
			name  string
			grams []int64
			tare  int64
		}{
			{"negative grams", []int64{-1}, 0},
			{"negative tare", []int64{100}, -1},
			{"overflow sum", []int64{math.MaxInt64, 1}, 0},
			{"overflow tare", []int64{math.MaxInt64}, 1},
		}
		for _, c := range cases {
			if _, err := TotalWeight(c.grams, c.tare); !errors.Is(err, ErrInvalid) {
				t.Errorf("%s: err = %v, want ErrInvalid", c.name, err)
			}
		}
	})
}

func genParams(t *rapid.T) DiscountParams {
	switch rapid.IntRange(0, 2).Draw(t, "kind") {
	case 0:
		return DiscountParams{Kind: DiscountPercent,
			Percent:        rapid.Int64Range(1, 100).Draw(t, "pct"),
			MaxDiscountIDR: rapid.Int64Range(0, 5_000_000).Draw(t, "cap")}
	case 1:
		return DiscountParams{Kind: DiscountFixed, ValueIDR: rapid.Int64Range(0, 5_000_000).Draw(t, "fixed")}
	}
	return DiscountParams{Kind: DiscountShipping, ValueIDR: rapid.Int64Range(0, 100_000).Draw(t, "subsidy")}
}

func TestProperties(t *testing.T) {
	t.Run("[DSC-06] discount bounds", rapid.MakeCheck(func(t *rapid.T) {
		p := genParams(t)
		sub := rapid.Int64Range(0, 100_000_000).Draw(t, "sub")
		ship := rapid.Int64Range(0, 200_000).Draw(t, "ship")
		d, err := Discount(p, sub, ship)
		if err != nil {
			t.Fatal(err)
		}
		if d < 0 {
			t.Fatalf("negative discount %d", d)
		}
		switch p.Kind {
		case DiscountShipping:
			if d > ship || d > p.ValueIDR {
				t.Fatalf("shipping discount %d over ship %d / value %d", d, ship, p.ValueIDR)
			}
		case DiscountPercent:
			if d > sub || (p.MaxDiscountIDR > 0 && d > p.MaxDiscountIDR) {
				t.Fatalf("percent discount %d sub %d cap %d", d, sub, p.MaxDiscountIDR)
			}
			// floor: d*100 <= sub*pct < (d+1)*100 unless capped
			exact := sub * p.Percent
			if (p.MaxDiscountIDR == 0 || exact/100 <= p.MaxDiscountIDR) && d != exact/100 {
				t.Fatalf("not floor: d=%d exact/100=%d", d, exact/100)
			}
		case DiscountFixed:
			if d > sub || d > p.ValueIDR {
				t.Fatalf("fixed discount %d sub %d value %d", d, sub, p.ValueIDR)
			}
		}
	}))

	t.Run("[DSC-06] percent monotonic in subtotal and exact on huge", rapid.MakeCheck(func(t *rapid.T) {
		pct := rapid.Int64Range(1, 100).Draw(t, "pct")
		a := rapid.Int64Range(0, math.MaxInt64-1).Draw(t, "a")
		b := rapid.Int64Range(a, math.MaxInt64).Draw(t, "b")
		p := DiscountParams{Kind: DiscountPercent, Percent: pct}
		da, err1 := Discount(p, a, 0)
		db, err2 := Discount(p, b, 0)
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		if da > db || da > a || db > b || da < 0 {
			t.Fatalf("da=%d db=%d a=%d b=%d", da, db, a, b)
		}
		// floor(a*pct/100) via remainder identity
		if da != a/100*pct+(a%100)*pct/100 {
			t.Fatalf("da mismatch")
		}
	}))

	t.Run("[PAY-01] transfer identity", rapid.MakeCheck(func(t *rapid.T) {
		lines := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) Line {
			return Line{UnitPriceIDR: rapid.Int64Range(0, 100_000_000).Draw(t, "price"), Qty: rapid.IntRange(1, 50).Draw(t, "qty")}
		}), 0, 10).Draw(t, "lines")
		sub, err := Subtotal(lines)
		if err != nil {
			t.Fatal(err)
		}
		var want int64
		for _, l := range lines {
			want += l.UnitPriceIDR * int64(l.Qty)
		}
		if sub != want {
			t.Fatalf("subtotal %d want %d", sub, want)
		}
		p := genParams(t)
		ship := rapid.Int64Range(0, 200_000).Draw(t, "ship")
		d, err := Discount(p, sub, ship)
		if err != nil {
			t.Fatal(err)
		}
		code := rapid.Int64Range(101, 999).Draw(t, "code")
		b, err := ComputeBreakdown(sub, d, ship, code)
		if err != nil {
			t.Fatal(err)
		}
		if b.Transfer != sub-d+ship+code || b.Base != sub-d+ship || b.Transfer != b.Base+code || b.Transfer < 0 {
			t.Fatalf("breakdown %+v", b)
		}
		tr, err := TransferAmount(sub, d, ship, code)
		if err != nil || tr != b.Transfer {
			t.Fatalf("TransferAmount %d, %v vs %d", tr, err, b.Transfer)
		}
		// strictly monotonic in unique code
		code2 := rapid.Int64Range(code+1, 1000).Draw(t, "code2")
		tr2, err := TransferAmount(sub, d, ship, code2)
		if err != nil || tr2 <= tr || tr2-tr != code2-code {
			t.Fatalf("not monotonic: %d %d", tr, tr2)
		}
	}))

	t.Run("[SHP-14] round up", rapid.MakeCheck(func(t *rapid.T) {
		cost := rapid.Int64Range(0, 10_000_000).Draw(t, "cost")
		r := rapid.Int64Range(1, 5000).Draw(t, "r")
		got := RoundUpInstantRate(cost, r)
		if got < cost || got-cost >= r || got%r != 0 {
			t.Fatalf("cost=%d r=%d got=%d", cost, r, got)
		}
	}))

	t.Run("[SHP-03] weight", rapid.MakeCheck(func(t *rapid.T) {
		g := rapid.SliceOfN(rapid.Int64Range(0, 10_000_000), 0, 10).Draw(t, "g")
		tare := rapid.Int64Range(0, 5000).Draw(t, "tare")
		var want int64 = tare
		for _, x := range g {
			want += x
		}
		got, err := TotalWeight(g, tare)
		if err != nil || got != want {
			t.Fatalf("got %d, %v want %d", got, err, want)
		}
	}))
}
