package orderflow_test

import (
	"errors"
	"testing"

	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
)

// A NUL byte is refused by Postgres, so unchecked text turned into a 500.
func TestControlCharactersRefused(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	const bad = "Jl. Baru No. 99\x00 Cilandak"
	ship := orderflow.ShipmentInput{Courier: "JNE", Service: "REG", TrackingNumber: "X\x001"}
	for name, call := range map[string]func() error{
		"[ORD-12] address": func() error { _, err := e.Flow.UpdateAddress(e.Ctx, adminEmail, o.OrderID, bad); return err },
		"[SHP-08] shipment": func() error {
			_, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, ship)
			return err
		},
		"[PAY-13] sender name": func() error {
			_, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{SenderName: bad})
			return err
		},
		"[PAY-08] admin note":   func() error { _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, bad); return err },
		"[PAY-10] recover note": func() error { _, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, bad); return err },
		"[ORD-10] lookup":       func() error { _, err := e.Flow.Lookup(e.Ctx, bad, "a@b.com", ""); return err },
	} {
		t.Run(name, func(t *testing.T) {
			if err := call(); !errors.Is(err, orderflow.ErrValidation) {
				t.Errorf("error = %v, want ErrValidation", err)
			}
		})
	}
	t.Run("[ORD-12] line breaks stay allowed in an address", func(t *testing.T) {
		if _, err := e.Flow.UpdateAddress(e.Ctx, adminEmail, o.OrderID, "Jl. Baru No. 99\nRT 01"); err != nil {
			t.Errorf("error = %v", err)
		}
	})
}
