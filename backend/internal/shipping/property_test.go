package shipping_test

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"smallroastery/internal/shipping"
)

func genClassPromise(t *rapid.T, label string) shipping.ClassPromise {
	days := rapid.SliceOfNDistinct(rapid.IntRange(0, 6), 1, 7, rapid.ID[int]).Draw(t, label+"days")
	cp := shipping.ClassPromise{}
	for _, dd := range days {
		cp.ShipDays = append(cp.ShipDays, time.Weekday(dd))
	}
	a := rapid.IntRange(0, 24*60-1).Draw(t, label+"a")
	b := rapid.IntRange(0, 24*60-1).Draw(t, label+"b")
	if a > b {
		a, b = b, a
	}
	cp.WindowStart = shipping.TimeOfDay(time.Duration(a) * time.Minute)
	cp.WindowEnd = shipping.TimeOfDay(time.Duration(b) * time.Minute)
	return cp
}

func has(days []time.Weekday, w time.Weekday) bool {
	for _, x := range days {
		if x == w {
			return true
		}
	}
	return false
}

func TestEstShipDateProperties_SHP16(t *testing.T) {
	base := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	rapid.Check(t, func(t *rapid.T) {
		p := shipping.ShippingPromise{Instant: genClassPromise(t, "i"), Regular: genClassPromise(t, "r")}
		nClosed := rapid.IntRange(0, 20).Draw(t, "nClosed")
		closed := map[shipping.Date]bool{}
		for range nClosed {
			day := base.AddDate(0, 0, rapid.IntRange(0, 5*365).Draw(t, "closedOff"))
			dt := shipping.Date{Year: day.Year(), Month: day.Month(), Day: day.Day()}
			closed[dt] = true
			p.ClosedDates = append(p.ClosedDates, dt)
		}
		class := rapid.SampledFrom([]shipping.Class{shipping.ClassInstant, shipping.ClassRegular}).Draw(t, "class")
		cp := p.Regular
		if class == shipping.ClassInstant {
			cp = p.Instant
		}
		zone := time.FixedZone("x", rapid.IntRange(-12, 14).Draw(t, "zoneH")*3600)
		secs := rapid.Int64Range(0, 5*365*86400).Draw(t, "secs")
		now := base.Add(time.Duration(secs) * time.Second).In(zone)

		got := shipping.EstShipDate(now, class, p)

		lj := now.In(shipping.Jakarta())
		paidDay := time.Date(lj.Year(), lj.Month(), lj.Day(), 0, 0, 0, 0, shipping.Jakarta())
		valid := func(dd time.Time) bool {
			return has(cp.ShipDays, dd.Weekday()) && !closed[shipping.Date{Year: dd.Year(), Month: dd.Month(), Day: dd.Day()}]
		}

		if got.Location().String() != "Asia/Jakarta" || !got.Equal(time.Date(got.Year(), got.Month(), got.Day(), 0, 0, 0, 0, shipping.Jakarta())) {
			t.Fatalf("not Jakarta midnight: %v", got)
		}
		if !valid(got) {
			t.Fatalf("result %v is not a valid ship day (weekday %v)", got, got.Weekday())
		}
		if got.Before(paidDay) {
			t.Fatalf("result %v before paid day %v", got, paidDay)
		}
		// minimality: earliest valid day on/after the first candidate day
		sinceMidnight := lj.Sub(paidDay)
		first := paidDay
		if sinceMidnight > time.Duration(cp.WindowEnd) {
			first = paidDay.AddDate(0, 0, 1)
		}
		for dd := first; dd.Before(got); dd = dd.AddDate(0, 0, 1) {
			if valid(dd) {
				t.Fatalf("earlier valid day %v exists before result %v", dd, got)
			}
		}
		if got.Before(first) {
			t.Fatalf("result %v before first candidate %v (paid after cutoff)", got, first)
		}

		// monotonic: paying later never ships earlier
		later := shipping.EstShipDate(now.Add(time.Duration(rapid.IntRange(0, 3*86400).Draw(t, "dt"))*time.Second), class, p)
		if later.Before(got) {
			t.Fatalf("later payment ships earlier: %v < %v", later, got)
		}

		// IsLate consistency
		if shipping.IsLate(now, now, class, p) {
			t.Fatal("paying now cannot be late")
		}
		endOfShipDay := got.AddDate(0, 0, 1)
		if shipping.IsLate(now, endOfShipDay.Add(-time.Second), class, p) {
			t.Fatal("late before the ship day ended")
		}
		if !shipping.IsLate(now, endOfShipDay, class, p) {
			t.Fatal("not late once the ship day ended")
		}
	})
}
