package shipping

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Asia/Jakarta must resolve on minimal hosts
)

var jakarta = mustLoc("Asia/Jakarta")

func mustLoc(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.FixedZone("WIB", 7*3600) // Jakarta has no DST
	}
	return loc
}

// Jakarta is the business time zone.
func Jakarta() *time.Location { return jakarta }

// TimeOfDay is the offset from local midnight.
type TimeOfDay time.Duration

// ParseTimeOfDay parses "HH:MM".
func ParseTimeOfDay(s string) (TimeOfDay, error) {
	h, m, ok := strings.Cut(s, ":")
	if !ok || len(h) != 2 || len(m) != 2 {
		return 0, fmt.Errorf("parse time of day %q: want HH:MM", s)
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, fmt.Errorf("parse time of day %q: out of range", s)
	}
	return TimeOfDay(time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute), nil
}

// Date is a calendar date without zone (business days are Jakarta dates).
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// ParseDate parses "YYYY-MM-DD".
func ParseDate(s string) (Date, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return Date{}, fmt.Errorf("parse date %q: %w", s, err)
	}
	return Date{t.Year(), t.Month(), t.Day()}, nil
}

// ClassPromise is the promise of one courier class. Paid on a ship day at or
// before WindowEnd (cut-off) ships that day; later ships on the next ship day.
// WindowStart is informational: paying before it still ships the same day.
type ClassPromise struct {
	WindowStart, WindowEnd TimeOfDay
	ShipDays               []time.Weekday
}

// ShippingPromise is the per-class promise setting plus days the shop is closed.
type ShippingPromise struct {
	Instant, Regular ClassPromise
	ClosedDates      []Date
}

// Validate checks the setting values.
func (p ShippingPromise) Validate() error {
	for name, cp := range map[string]ClassPromise{"instant": p.Instant, "regular": p.Regular} {
		if len(cp.ShipDays) == 0 {
			return fmt.Errorf("%s promise: %w", name, errors.New("no ship days"))
		}
		if cp.WindowStart < 0 || cp.WindowEnd < cp.WindowStart || time.Duration(cp.WindowEnd) >= 24*time.Hour {
			return fmt.Errorf("%s promise: invalid window", name)
		}
	}
	return nil
}

func (p ShippingPromise) forClass(c Class) ClassPromise {
	if c == ClassInstant {
		return p.Instant
	}
	return p.Regular
}

func (cp ClassPromise) shipsOn(w time.Weekday) bool {
	if len(cp.ShipDays) == 0 {
		return true
	}
	for _, d := range cp.ShipDays {
		if d == w {
			return true
		}
	}
	return false
}

// EstShipDate returns the Jakarta-midnight date the order is expected to ship,
// based on the payment time (or creation time before payment).
func EstShipDate(now time.Time, class Class, p ShippingPromise) time.Time {
	cp := p.forClass(class)
	l := now.In(jakarta)
	day := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, jakarta)
	if l.Sub(day) > time.Duration(cp.WindowEnd) {
		day = day.AddDate(0, 0, 1)
	}
	closed := make(map[Date]bool, len(p.ClosedDates))
	for _, c := range p.ClosedDates {
		closed[c] = true
	}
	// Bounded so a fully closed calendar cannot loop forever.
	for range 3660 {
		if cp.shipsOn(day.Weekday()) && !closed[Date{day.Year(), day.Month(), day.Day()}] {
			break
		}
		day = day.AddDate(0, 0, 1)
	}
	return day
}

// IsLate reports whether an unshipped order is past its promise: the ship day
// (Jakarta) has ended.
func IsLate(paidAt, now time.Time, class Class, p ShippingPromise) bool {
	return !now.Before(EstShipDate(paidAt, class, p).AddDate(0, 0, 1))
}
