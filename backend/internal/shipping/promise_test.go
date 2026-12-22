package shipping_test

import (
	"testing"
	"time"

	"smallroastery/internal/shipping"
)

var jkt = shipping.Jakarta()

func tod(t *testing.T, s string) shipping.TimeOfDay {
	t.Helper()
	v, err := shipping.ParseTimeOfDay(s)
	if err != nil {
		t.Fatalf("ParseTimeOfDay(%q): %v", s, err)
	}
	return v
}

func testPromise(t *testing.T, closed ...shipping.Date) shipping.ShippingPromise {
	return shipping.ShippingPromise{
		Instant: shipping.ClassPromise{
			WindowStart: tod(t, "08:00"), WindowEnd: tod(t, "14:00"),
			ShipDays: []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday},
		},
		Regular: shipping.ClassPromise{
			WindowStart: tod(t, "00:00"), WindowEnd: tod(t, "15:00"),
			ShipDays: []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday},
		},
		ClosedDates: closed,
	}
}

func d(y int, m time.Month, day int) shipping.Date { return shipping.Date{Year: y, Month: m, Day: day} }

func TestEstShipDate(t *testing.T) {
	// 2026-12-21 is a Monday.
	at := func(y int, m time.Month, day, h, mi, s int) time.Time { return time.Date(y, m, day, h, mi, s, 0, jkt) }
	day := func(y int, m time.Month, dd int) time.Time { return time.Date(y, m, dd, 0, 0, 0, 0, jkt) }

	cases := []struct {
		name   string
		id     string
		class  shipping.Class
		now    time.Time
		closed []shipping.Date
		want   time.Time
	}{
		{"instant inside window", "SHP-11", shipping.ClassInstant, at(2026, 12, 21, 10, 0, 0), nil, day(2026, 12, 21)},
		{"instant before window opens ships same day", "SHP-11", shipping.ClassInstant, at(2026, 12, 21, 7, 59, 0), nil, day(2026, 12, 21)},
		{"instant exactly at window start", "SHP-11", shipping.ClassInstant, at(2026, 12, 21, 8, 0, 0), nil, day(2026, 12, 21)},
		{"instant exactly at window end is inside", "SHP-11", shipping.ClassInstant, at(2026, 12, 21, 14, 0, 0), nil, day(2026, 12, 21)},
		{"instant one second after window end", "SHP-11", shipping.ClassInstant, at(2026, 12, 21, 14, 0, 1), nil, day(2026, 12, 22)},
		{"regular exactly at cutoff", "SHP-11", shipping.ClassRegular, at(2026, 12, 21, 15, 0, 0), nil, day(2026, 12, 21)},
		{"regular one second after cutoff", "SHP-11", shipping.ClassRegular, at(2026, 12, 21, 15, 0, 1), nil, day(2026, 12, 22)},
		{"regular midnight start of day", "SHP-11", shipping.ClassRegular, at(2026, 12, 21, 0, 0, 0), nil, day(2026, 12, 21)},
		{"regular Friday night skips weekend", "SHP-16", shipping.ClassRegular, at(2026, 12, 25, 20, 0, 0), nil, day(2026, 12, 28)},
		{"instant Friday night ships Saturday", "SHP-16", shipping.ClassInstant, at(2026, 12, 25, 20, 0, 0), nil, day(2026, 12, 26)},
		{"instant Saturday night skips Sunday", "SHP-16", shipping.ClassInstant, at(2026, 12, 26, 20, 0, 0), nil, day(2026, 12, 28)},
		{"regular Saturday daytime", "SHP-16", shipping.ClassRegular, at(2026, 12, 26, 10, 0, 0), nil, day(2026, 12, 28)},
		{"regular Sunday", "SHP-16", shipping.ClassRegular, at(2026, 12, 27, 10, 0, 0), nil, day(2026, 12, 28)},
		{"31 Dec after cutoff crosses year", "SHP-16", shipping.ClassRegular, at(2026, 12, 31, 16, 0, 0), nil, day(2027, 1, 1)},
		{"31 Dec after cutoff, 1 Jan closed", "SHP-16", shipping.ClassRegular, at(2026, 12, 31, 16, 0, 0), []shipping.Date{d(2027, 1, 1)}, day(2027, 1, 4)},
		{"31 Dec before cutoff but closed", "SHP-16", shipping.ClassRegular, at(2026, 12, 31, 10, 0, 0), []shipping.Date{d(2026, 12, 31)}, day(2027, 1, 1)},
		{"31 Dec before cutoff open", "SHP-16", shipping.ClassRegular, at(2026, 12, 31, 10, 0, 0), nil, day(2026, 12, 31)},
		{"month boundary", "SHP-16", shipping.ClassRegular, at(2026, 11, 30, 16, 0, 0), nil, day(2026, 12, 1)},
		{"consecutive closed dates", "SHP-16", shipping.ClassRegular, at(2026, 12, 23, 16, 0, 0), []shipping.Date{d(2026, 12, 24), d(2026, 12, 25)}, day(2026, 12, 28)},
		{"closed date unrelated to paid day", "SHP-16", shipping.ClassRegular, at(2026, 12, 21, 10, 0, 0), []shipping.Date{d(2026, 12, 22)}, day(2026, 12, 21)},
		{"UTC input 08:30 is 15:30 Jakarta, after cutoff", "SHP-11", shipping.ClassRegular, time.Date(2026, 12, 21, 8, 30, 0, 0, time.UTC), nil, day(2026, 12, 22)},
		{"UTC input 08:00 is 15:00 Jakarta, exactly cutoff", "SHP-11", shipping.ClassRegular, time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC), nil, day(2026, 12, 21)},
		{"UTC date still Thursday but Jakarta Friday", "SHP-16", shipping.ClassRegular, time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC), nil, day(2026, 12, 25)},
		{"UTC late Monday is Tuesday in Jakarta", "SHP-16", shipping.ClassRegular, time.Date(2026, 12, 21, 17, 30, 0, 0, time.UTC), nil, day(2026, 12, 22)},
	}
	for _, tc := range cases {
		t.Run(tc.id+"/"+tc.name, func(t *testing.T) {
			got := shipping.EstShipDate(tc.now, tc.class, testPromise(t, tc.closed...))
			if !got.Equal(tc.want) {
				t.Fatalf("EstShipDate(%v) = %v, want %v", tc.now, got, tc.want)
			}
			if got.Location().String() != "Asia/Jakarta" {
				t.Fatalf("location = %v, want Asia/Jakarta", got.Location())
			}
		})
	}
}

func TestIsLate_SHP12(t *testing.T) {
	at := func(y int, m time.Month, day, h, mi, s int) time.Time { return time.Date(y, m, day, h, mi, s, 0, jkt) }
	cases := []struct {
		name  string
		class shipping.Class
		paid  time.Time
		now   time.Time
		want  bool
	}{
		{"regular paid in time, same day end", shipping.ClassRegular, at(2026, 12, 21, 10, 0, 0), at(2026, 12, 21, 23, 59, 59), false},
		{"regular paid in time, next midnight late", shipping.ClassRegular, at(2026, 12, 21, 10, 0, 0), at(2026, 12, 22, 0, 0, 0), true},
		{"regular after cutoff ships tomorrow, not late tomorrow end", shipping.ClassRegular, at(2026, 12, 21, 16, 0, 0), at(2026, 12, 22, 23, 59, 59), false},
		{"regular after cutoff late day after", shipping.ClassRegular, at(2026, 12, 21, 16, 0, 0), at(2026, 12, 23, 0, 0, 0), true},
		{"Friday night paid, still fine on weekend", shipping.ClassRegular, at(2026, 12, 25, 20, 0, 0), at(2026, 12, 27, 12, 0, 0), false},
		{"Friday night paid, Monday end fine", shipping.ClassRegular, at(2026, 12, 25, 20, 0, 0), at(2026, 12, 28, 23, 59, 0), false},
		{"Friday night paid, Tuesday late", shipping.ClassRegular, at(2026, 12, 25, 20, 0, 0), at(2026, 12, 29, 0, 0, 0), true},
		{"instant paid in window, next day late", shipping.ClassInstant, at(2026, 12, 21, 9, 0, 0), at(2026, 12, 22, 0, 0, 0), true},
		{"instant paid in window, same day not late", shipping.ClassInstant, at(2026, 12, 21, 9, 0, 0), at(2026, 12, 21, 20, 0, 0), false},
		{"now before paid is never late", shipping.ClassRegular, at(2026, 12, 21, 9, 0, 0), at(2026, 12, 20, 9, 0, 0), false},
		{"UTC now evaluated in Jakarta", shipping.ClassRegular, at(2026, 12, 21, 10, 0, 0), time.Date(2026, 12, 21, 17, 0, 0, 0, time.UTC), true},
	}
	for _, tc := range cases {
		t.Run("SHP-12/"+tc.name, func(t *testing.T) {
			if got := shipping.IsLate(tc.paid, tc.now, tc.class, testPromise(t)); got != tc.want {
				t.Fatalf("IsLate = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParse_SHP11(t *testing.T) {
	if v, err := shipping.ParseTimeOfDay("14:30"); err != nil || v != shipping.TimeOfDay(14*time.Hour+30*time.Minute) {
		t.Fatalf("ParseTimeOfDay(14:30) = %v, %v", v, err)
	}
	for _, bad := range []string{"", "24:00", "7:5", "12:60", "ab:cd", "-1:00", "7:05", "07:5", "ab:30", "10:cd"} {
		if _, err := shipping.ParseTimeOfDay(bad); err == nil {
			t.Errorf("ParseTimeOfDay(%q) expected error", bad)
		}
	}
	// upper bounds are inclusive
	if v, err := shipping.ParseTimeOfDay("23:59"); err != nil || v != shipping.TimeOfDay(23*time.Hour+59*time.Minute) {
		t.Fatalf("ParseTimeOfDay(23:59) = %v, %v", v, err)
	}
	if v, err := shipping.ParseDate("2026-12-31"); err != nil || v != d(2026, 12, 31) {
		t.Fatalf("ParseDate = %v, %v", v, err)
	}
	for _, bad := range []string{"", "2026-13-01", "2026-02-30", "31-12-2026"} {
		if _, err := shipping.ParseDate(bad); err == nil {
			t.Errorf("ParseDate(%q) expected error", bad)
		}
	}
}

func TestPromiseValidate_SHP11(t *testing.T) {
	if err := testPromise(t).Validate(); err != nil {
		t.Fatalf("valid promise rejected: %v", err)
	}
	bad := testPromise(t)
	bad.Instant.WindowStart, bad.Instant.WindowEnd = tod(t, "14:00"), tod(t, "08:00")
	if bad.Validate() == nil {
		t.Error("start after end must be invalid")
	}
	bad = testPromise(t)
	bad.Regular.ShipDays = nil
	if bad.Validate() == nil {
		t.Error("empty ship days must be invalid")
	}

	eq := testPromise(t)
	eq.Regular.WindowStart, eq.Regular.WindowEnd = tod(t, "12:00"), tod(t, "12:00")
	if err := eq.Validate(); err != nil {
		t.Errorf("start == end must be valid: %v", err)
	}
	late := testPromise(t)
	late.Regular.WindowEnd = tod(t, "23:59")
	if err := late.Validate(); err != nil {
		t.Errorf("end 23:59 must be valid: %v", err)
	}
	late.Regular.WindowEnd = shipping.TimeOfDay(24 * time.Hour)
	if late.Validate() == nil {
		t.Error("end 24:00 must be invalid")
	}
}
