package orderflow_test

import (
	"testing"

	"smallroastery/internal/notify"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/settings"
)

// itemsOf maps the 100 g and the 250 g line (the default order) to their email lines.
func itemsOf(t *testing.T, d notify.OrderEmailData) (l100, l250 notify.ItemLine) {
	t.Helper()
	if len(d.Items) != 2 {
		t.Fatalf("email items = %+v, want 2", d.Items)
	}
	return d.Items[0], d.Items[1]
}

func TestNFR08_EmailItemData(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 200, orderflowtest.Date(2026, 12, 18)) // exactly the 2 x 100 g line
	e.Roasted(e.Gayo, 2000, orderflowtest.Date(2026, 12, 20))
	pirt := "P-IRT 2093374010001-27"
	e.Update(settings.Patch{PirtNumber: &pirt})
	o := e.Order()

	t.Run("[NFR-08] order created: weight snapshot and PIRT", func(t *testing.T) {
		got := e.Mail.Of("created")
		if len(got) != 1 {
			t.Fatalf("created mails = %d", len(got))
		}
		l100, l250 := itemsOf(t, got[0])
		if l100.WeightG != 100 || l250.WeightG != 250 {
			t.Errorf("weights = %d, %d, want 100, 250", l100.WeightG, l250.WeightG)
		}
		if got[0].PirtNumber != pirt {
			t.Errorf("PIRT = %q, want %q", got[0].PirtNumber, pirt)
		}
	})

	// A later change of the variant must not rewrite what the buyer bought.
	e.Exec(`UPDATE product_variants SET weight_g = 999 WHERE id = $1`, e.V250)
	if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
		t.Fatal(err)
	}
	t.Run("[NFR-08] payment email: same data from the database", func(t *testing.T) {
		got := e.Mail.Of("payment")
		if len(got) != 1 {
			t.Fatalf("payment mails = %d", len(got))
		}
		l100, l250 := itemsOf(t, got[0])
		if l100.WeightG != 100 || l250.WeightG != 250 {
			t.Errorf("weights = %d, %d, want the snapshot 100, 250", l100.WeightG, l250.WeightG)
		}
		if got[0].PirtNumber != pirt {
			t.Errorf("PIRT = %q", got[0].PirtNumber)
		}
	})

	if _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, orderflow.ShipmentInput{Courier: "JNE", Service: "REG", TrackingNumber: "JNE1"}); err != nil {
		t.Fatal(err)
	}
	t.Run("[NFR-08] shipped email: same data", func(t *testing.T) {
		got := e.Mail.Of("shipped")
		if len(got) != 1 {
			t.Fatalf("shipped mails = %d", len(got))
		}
		l100, l250 := itemsOf(t, got[0])
		if l100.WeightG != 100 || l250.WeightG != 250 || got[0].PirtNumber != pirt {
			t.Errorf("shipped data = %+v pirt %q", got[0].Items, got[0].PirtNumber)
		}
	})
}

func TestNFR08_NoPirtWhenUnset(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"created", "payment"} {
		if got := e.Mail.Of(kind)[0].PirtNumber; got != "" {
			t.Errorf("%s: PIRT = %q, want empty", kind, got)
		}
	}
}
