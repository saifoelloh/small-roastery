package orderflow_test

import (
	"encoding/json"
	"strings"
	"testing"

	"smallroastery/internal/checkout"
	"smallroastery/internal/orderflow/orderflowtest"
)

func storedNote(e *orderflowtest.Env, order checkout.Created) *string {
	e.T.Helper()
	var n *string
	if err := e.Pool.QueryRow(e.Ctx, `SELECT note FROM orders WHERE id = $1`, order.OrderID).Scan(&n); err != nil {
		e.T.Fatal(err)
	}
	return n
}

func TestBuyerNoteIsStored(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 20000, orderflowtest.Date(2026, 12, 20))
	phone := 0
	order := func(note string) checkout.Created {
		phone++
		return e.Order(func(in *checkout.Input) {
			in.Note = note
			in.Phone, in.Email = "08136000000"[:10]+string(rune('0'+phone)), string(rune('a'+phone))+"@example.com"
		})
	}

	t.Run("[CHK-02] the note is stored trimmed and shown to the admin", func(t *testing.T) {
		o := order("  Tolong bubuk kasar, kirim pagi  ")
		got := storedNote(e, o)
		if got == nil || *got != "Tolong bubuk kasar, kirim pagi" {
			t.Fatalf("stored note = %v", got)
		}
		a, err := e.Flow.AdminGet(e.Ctx, o.OrderID)
		if err != nil {
			t.Fatal(err)
		}
		if a.Note == nil || *a.Note != "Tolong bubuk kasar, kirim pagi" {
			t.Errorf("admin note = %v", a.Note)
		}
	})
	t.Run("[CHK-02] no note, or only spaces, is stored as NULL", func(t *testing.T) {
		for _, n := range []string{"", "   "} {
			o := order(n)
			if got := storedNote(e, o); got != nil {
				t.Errorf("note %q stored as %q, want NULL", n, *got)
			}
			if a, _ := e.Flow.AdminGet(e.Ctx, o.OrderID); a.Note != nil {
				t.Errorf("admin note for %q = %q, want nil", n, *a.Note)
			}
		}
	})
	t.Run("[CHK-02] a 500 character note is kept whole", func(t *testing.T) {
		long := strings.Repeat("k", 500)
		o := order(long)
		if got := storedNote(e, o); got == nil || len(*got) != 500 {
			t.Errorf("stored length = %v, want 500", got)
		}
	})
	t.Run("[CHK-02] the database refuses a note over 500 characters", func(t *testing.T) {
		o := order("ok")
		_, err := e.Pool.Exec(e.Ctx, `UPDATE orders SET note = $2 WHERE id = $1`, o.OrderID, strings.Repeat("k", 501))
		if err == nil {
			t.Fatal("a 501 character note was accepted by the database")
		}
	})
	t.Run("[ORD-05] the buyer's page never shows the note", func(t *testing.T) {
		o := order("catatan pribadi rahasia")
		v := mustTrack(t, e, o.TrackingToken)
		raw, _ := json.Marshal(v)
		if strings.Contains(string(raw), "catatan pribadi rahasia") {
			t.Errorf("the public page leaks the note: %s", raw)
		}
	})
}
