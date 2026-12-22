package orderflow_test

import (
	"errors"
	"slices"
	"testing"

	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/orders"
)

// The edit actions must be offered exactly when the edit endpoints accept the edit.
func TestEditActionsMatchTheEditEndpoints(t *testing.T) {
	for _, status := range orders.AllStatuses() {
		t.Run("[ORD-12] "+string(status), func(t *testing.T) {
			e := orderflowtest.NewStocked(t)
			o := e.Order()
			e.Exec(`UPDATE orders SET status = $2, paid_at = now() WHERE id = $1`, o.OrderID, string(status))
			a, err := e.Flow.AdminGet(e.Ctx, o.OrderID)
			if err != nil {
				t.Fatal(err)
			}
			offersAddress := slices.Contains(a.EditActions, orderflow.ActionEditAddress)
			offersShipment := slices.Contains(a.EditActions, orderflow.ActionEditShipment)

			_, err = e.Flow.UpdateAddress(e.Ctx, adminEmail, o.OrderID, "Jl. Baru No. 9, Bandung")
			if accepted := err == nil; accepted != offersAddress {
				t.Errorf("[ORD-12] address edit accepted=%v (err %v) but edit_address offered=%v", accepted, err, offersAddress)
			}
			if err != nil && !errors.Is(err, orderflow.ErrAddressLocked) {
				t.Errorf("[ORD-12] unexpected address error: %v", err)
			}

			e.Exec(`UPDATE orders SET status = $2 WHERE id = $1`, o.OrderID, string(status))
			_, err = e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, orderflow.ShipmentInput{Courier: "JNE", Service: "REG", TrackingNumber: "X9"})
			corrected := err == nil && e.Status(o.OrderID) == string(status) // PROCESSING ships instead of correcting
			if corrected != offersShipment {
				t.Errorf("[SHP-15] shipment correction accepted=%v (err %v) but edit_shipment offered=%v", corrected, err, offersShipment)
			}
		})
	}
}

func TestEditActionsDoNotChangeTheStateMachineActions(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	a, err := e.Flow.AdminGet(e.Ctx, o.OrderID)
	if err != nil {
		t.Fatal(err)
	}
	if want := []orderflow.Action{orderflow.ActionApprove}; !slices.Equal(a.AllowedActions, want) {
		t.Errorf("[ORD-01] AWAITING_PAYMENT allowed_actions = %v, want %v", a.AllowedActions, want)
	}
	if want := []orderflow.Action{orderflow.ActionEditAddress}; !slices.Equal(a.EditActions, want) {
		t.Errorf("[ORD-12] AWAITING_PAYMENT edit actions = %v, want %v", a.EditActions, want)
	}
}
