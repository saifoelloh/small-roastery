package orderflow_test

import (
	"testing"

	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
)

// Couriers' sites refuse a number pasted with the spaces it was printed with (UX A2).
func TestTrackingNumberHasNoSpaces(t *testing.T) {
	t.Run("[SHP-08] spaces inside the tracking number are dropped, the courier name keeps its own", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		a, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, orderflow.ShipmentInput{Courier: "J&T Express", Service: "EZ", TrackingNumber: " JP 1234\t5678\u00a090 "})
		if err != nil {
			t.Fatal(err)
		}
		if a.Shipment == nil || a.Shipment.TrackingNumber != "JP1234567890" || a.Shipment.Courier != "J&T Express" {
			t.Fatalf("shipment = %+v, want tracking JP1234567890 and the courier name untouched", a.Shipment)
		}
	})
}
