package httpserver_test

import (
	"slices"
	"strings"
	"testing"

	"smallroastery/internal/orderflow/orderflowtest"
)

type datedOrderJSON struct {
	Items []struct {
		RoastDates []string `json:"roast_dates"`
	} `json:"items"`
}

func TestCAT04_RoastDateIsBackofficeOnly(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 300, orderflowtest.Date(2026, 12, 19)) // 200 g to the 100 g line, 100 g to the 250 g line
	e.Roasted(e.Gayo, 2000, orderflowtest.Date(2026, 12, 20))
	f := newFlowEnvOn(t, e, nil)
	o := f.order()

	roastDates := func(t *testing.T) [][]string {
		t.Helper()
		rec := f.admin("GET", "/api/admin/orders/"+o.OrderID.String(), "")
		if rec.Code != 200 {
			t.Fatalf("admin order: %d %s", rec.Code, rec.Body)
		}
		var out [][]string
		for _, it := range decodeJSON[datedOrderJSON](t, rec).Items {
			out = append(out, it.RoastDates)
		}
		return out
	}
	equal := func(a, b [][]string) bool { return slices.EqualFunc(a, b, slices.Equal[[]string]) }

	t.Run("[CAT-04][NFR-08] the admin order lists the roast dates of each line's batches", func(t *testing.T) {
		want := [][]string{{"2026-12-19"}, {"2026-12-19", "2026-12-20"}}
		if got := roastDates(t); !equal(got, want) {
			t.Errorf("roast_dates = %v, want %v", got, want)
		}
	})

	t.Run("[CAT-09] the buyer's order page carries no roast date", func(t *testing.T) {
		if body := f.do("GET", "/api/orders/track/"+o.TrackingToken, "", nil).Body.String(); strings.Contains(body, "roast_date") {
			t.Errorf("track view leaks a roast date: %s", body)
		}
	})

	t.Run("[CAT-04] batches of an expired order are released and not listed", func(t *testing.T) {
		e.Due(o.OrderID)
		if n, err := e.Flow.ExpireDue(e.Ctx); err != nil || n != 1 {
			t.Fatalf("expire: %d %v", n, err)
		}
		if got := roastDates(t); !equal(got, [][]string{{}, {}}) || got[0] == nil {
			t.Errorf("roast_dates = %#v, want two empty lists", got)
		}
	})
}
