package orderflow_test

import (
	"testing"
	"time"

	"smallroastery/internal/orderflow/orderflowtest"
)

func TestClaimStateExtended(t *testing.T) { // PAY-15
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	v, err := e.Flow.Track(e.Ctx, o.TrackingToken)
	if err != nil || v.Claim.Extended {
		t.Fatalf("[PAY-15] before any claim: extended=%v err=%v", v.Claim.Extended, err)
	}
	v = claim(t, e, o.TrackingToken)
	if !v.Claim.Extended {
		t.Error("[PAY-15] the first claim extends the window, so extended must be true")
	}
	e.Clk.Advance(11 * time.Minute)
	adminReturn(t, e, o.OrderID)
	if v, err = e.Flow.Track(e.Ctx, o.TrackingToken); err != nil || !v.Claim.Extended {
		t.Errorf("[PAY-15] the extension stays after the admin returns the order: extended=%v err=%v", v.Claim.Extended, err)
	}
}

func TestClaimStateNotExtendedByAlertOnlyClaim(t *testing.T) { // PAY-13, PAY-15
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	e.Due(o.OrderID) // deadline passed: a claim only alerts the admin and does not extend
	if v := claim(t, e, o.TrackingToken); v.Claim.Extended {
		t.Error("[PAY-15] an alert-only claim must not report an extension")
	}
}
