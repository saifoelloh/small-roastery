package checkout_test

import (
	"errors"
	"testing"

	"smallroastery/internal/checkout"
)

func TestInstantPinMustBeInTheArea(t *testing.T) {
	bandung := func(in *checkout.Input) { in.DestLat, in.DestLng = ptr(-6.911), ptr(107.61) }
	t.Run("[SHP-10] an instant pin far from the delivery area is refused", func(t *testing.T) {
		f := newStockedFx(t)
		svc, _ := f.withAreas(cilandak)

		_, err := svc.Create(f.ctx, f.input(f.oneBag, instant, bandung))
		if !errors.Is(err, checkout.ErrValidation) || f.orderCount() != 0 || f.reserveRows() != 0 {
			t.Fatalf("instant pin in Bandung for a Jakarta area: err=%v orders=%d, want a validation error and nothing stored", err, f.orderCount())
		}
		f.createWith(svc, instant)
		f.createWith(svc, bandung) // a regular courier does not use the pin
	})
	t.Run("[SHP-10] an area that cannot be looked up does not refuse the order", func(t *testing.T) {
		f := newStockedFx(t)
		svc, _ := f.withAreas() // the browser check still applies
		f.createWith(svc, instant, bandung)
	})
}
