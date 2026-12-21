package orderflow_test

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
)

type claimRow struct {
	Status                                                      string
	ClaimedAt, ClaimedTransferAt, ExtendedAt, UndoneAt, AlertAt *time.Time
	ExpiresAt                                                   time.Time
	Count                                                       int
	Sender                                                      *string
}

func claimRowOf(t *testing.T, e *orderflowtest.Env, id uuid.UUID) claimRow {
	t.Helper()
	var r claimRow
	err := e.Pool.QueryRow(e.Ctx, `SELECT status, payment_claimed_at, claimed_transfer_at, claim_extended_at, claim_undone_at, claim_alert_sent_at,
expires_at, claim_count, claim_sender_name FROM orders WHERE id = $1`, id).
		Scan(&r.Status, &r.ClaimedAt, &r.ClaimedTransferAt, &r.ExtendedAt, &r.UndoneAt, &r.AlertAt, &r.ExpiresAt, &r.Count, &r.Sender)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// adminReturn is the admin's return-to-pending at the CAS level.
func adminReturn(t *testing.T, e *orderflowtest.Env, id uuid.UUID) {
	t.Helper()
	tx, err := e.Pool.Begin(e.Ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(e.Ctx) //nolint:errcheck // no-op after commit
	if _, err := e.Orders.Transition(e.Ctx, tx, orders.TransitionInput{OrderID: id, From: orders.PaymentReview, To: orders.AwaitingPayment, Actor: orders.Admin, Note: "mutasi belum masuk"}); err != nil {
		t.Fatalf("return to pending: %v", err)
	}
	if err := tx.Commit(e.Ctx); err != nil {
		t.Fatal(err)
	}
}

func claim(t *testing.T, e *orderflowtest.Env, token string) orderflow.View {
	t.Helper()
	v, err := e.Flow.ClaimPayment(e.Ctx, token, orderflow.ClaimInput{})
	if err != nil {
		t.Fatalf("ClaimPayment: %v", err)
	}
	return v
}

func TestClaimPayment(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	e.Clk.Advance(5 * time.Minute)
	claimedAt := e.Clk.Now()
	transferred := claimedAt.Add(-30 * time.Minute)
	v, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{SenderName: "  Budi S  ", TransferredAt: &transferred})
	if err != nil {
		t.Fatalf("ClaimPayment: %v", err)
	}
	r := claimRowOf(t, e, o.OrderID)

	t.Run("[PAY-13] AWAITING_PAYMENT becomes PAYMENT_REVIEW and the claim is recorded", func(t *testing.T) {
		if r.Status != "PAYMENT_REVIEW" || v.Status != orders.PaymentReview {
			t.Errorf("status = %s, view %s", r.Status, v.Status)
		}
		if r.ClaimedAt == nil || !r.ClaimedAt.Equal(claimedAt) || r.Count != 1 {
			t.Errorf("claimed_at=%v count=%d", r.ClaimedAt, r.Count)
		}
		if r.Sender == nil || *r.Sender != "Budi S" || r.ClaimedTransferAt == nil || !r.ClaimedTransferAt.Equal(transferred) {
			t.Errorf("sender=%v transferred=%v", r.Sender, r.ClaimedTransferAt)
		}
		if got := e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND from_status = 'AWAITING_PAYMENT' AND to_status = 'PAYMENT_REVIEW' AND actor = 'BUYER'`, o.OrderID); got != 1 {
			t.Errorf("claim log rows = %d, want 1", got)
		}
		if got := len(e.Mail.Of("alert_claim")); got != 0 {
			t.Errorf("[NTF-09] alerts at claim time = %d, want 0 (the worker alerts after the undo window)", got)
		}
	})
	t.Run("[PAY-15] the first claim extends the deadline by exactly 6 hours", func(t *testing.T) {
		if want := o.ExpiresAt.Add(6 * time.Hour); !r.ExpiresAt.Equal(want) {
			t.Errorf("expires_at = %v, want %v", r.ExpiresAt, want)
		}
		if r.ExtendedAt == nil || !r.ExtendedAt.Equal(claimedAt) {
			t.Errorf("claim_extended_at = %v", r.ExtendedAt)
		}
	})
	t.Run("[PAY-13] the returned page shows the review state", func(t *testing.T) {
		if v.Claim.CanClaim || !v.Claim.CanUndo || v.Claim.ClaimCount != 1 || v.Claim.UndoDeadline == nil || !v.Claim.UndoDeadline.Equal(claimedAt.Add(180*time.Second)) {
			t.Errorf("claim state = %+v", v.Claim)
		}
		if !v.ExpiresAt.Equal(o.ExpiresAt.Add(6 * time.Hour)) {
			t.Errorf("view expires_at = %v", v.ExpiresAt)
		}
	})
}

func TestClaimExtensionFollowsSetting(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	e.Update(settings.Patch{ClaimExtensionHours: ptr(2)})
	o := e.Order()
	claim(t, e, o.TrackingToken)
	if got := claimRowOf(t, e, o.OrderID).ExpiresAt; !got.Equal(o.ExpiresAt.Add(2 * time.Hour)) {
		t.Errorf("[PAY-15] expires_at = %v, want +2h", got)
	}
}

func ptr[T any](v T) *T { return &v }

func TestClaimExtendsOnlyOnce(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	claim(t, e, o.TrackingToken)
	first := claimRowOf(t, e, o.OrderID)
	e.Clk.Advance(11 * time.Minute)
	adminReturn(t, e, o.OrderID)
	claim(t, e, o.TrackingToken)
	second := claimRowOf(t, e, o.OrderID)
	if !second.ExpiresAt.Equal(first.ExpiresAt) {
		t.Errorf("[PAY-15] second claim moved expires_at from %v to %v, want no further extension", first.ExpiresAt, second.ExpiresAt)
	}
	if !second.ExtendedAt.Equal(*first.ExtendedAt) || second.Count != 2 {
		t.Errorf("[PAY-15] claim_extended_at %v -> %v, count %d", first.ExtendedAt, second.ExtendedAt, second.Count)
	}
}

func TestClaimExtendsOnlyOnceAfterUndo(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	claim(t, e, o.TrackingToken)
	if _, err := e.Flow.UndoClaim(e.Ctx, o.TrackingToken); err != nil {
		t.Fatal(err)
	}
	extended := claimRowOf(t, e, o.OrderID).ExpiresAt
	e.Clk.Advance(10 * time.Minute)
	claim(t, e, o.TrackingToken)
	if got := claimRowOf(t, e, o.OrderID).ExpiresAt; !got.Equal(extended) {
		t.Errorf("[PAY-15] claim after undo moved expires_at to %v, want %v", got, extended)
	}
	if !extended.Equal(o.ExpiresAt.Add(6 * time.Hour)) {
		t.Errorf("[PAY-15] undo must keep the extension: expires_at = %v", extended)
	}
}

func TestClaimSpacingAndLimit(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	claim(t, e, o.TrackingToken)
	adminReturn(t, e, o.OrderID)

	t.Run("[PAY-14] a second claim before 10 minutes is too soon", func(t *testing.T) {
		e.Clk.Advance(9*time.Minute + 59*time.Second)
		if _, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{}); !errors.Is(err, orderflow.ErrClaimTooSoon) {
			t.Fatalf("error = %v, want ErrClaimTooSoon", err)
		}
		if got := claimRowOf(t, e, o.OrderID); got.Status != "AWAITING_PAYMENT" || got.Count != 1 {
			t.Errorf("a refused claim changed the order: %+v", got)
		}
	})
	t.Run("[PAY-14] exactly 10 minutes after the previous claim is allowed", func(t *testing.T) {
		e.Clk.Advance(time.Second)
		claim(t, e, o.TrackingToken)
	})
	t.Run("[PAY-14] the third claim is allowed and the fourth is refused", func(t *testing.T) {
		e.Clk.Advance(10 * time.Minute)
		adminReturn(t, e, o.OrderID)
		e.Clk.Advance(10 * time.Minute)
		claim(t, e, o.TrackingToken)
		if got := claimRowOf(t, e, o.OrderID).Count; got != 3 {
			t.Fatalf("claim_count = %d, want 3", got)
		}
		adminReturn(t, e, o.OrderID)
		e.Clk.Advance(time.Hour)
		if _, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{}); !errors.Is(err, orderflow.ErrClaimLimit) {
			t.Fatalf("fourth claim error = %v, want ErrClaimLimit", err)
		}
		v := mustTrack(t, e, o.TrackingToken)
		if v.Claim.CanClaim || v.Claim.ClaimCount != 3 {
			t.Errorf("claim state after the limit = %+v", v.Claim)
		}
	})
}

func TestClaimWrongStatus(t *testing.T) {
	for _, status := range []string{"PAYMENT_REVIEW", "PAID", "PROCESSING", "SHIPPED", "COMPLETED", "REFUND_REQUIRED", "REFUNDED"} {
		t.Run("[PAY-13] "+status+" is not claimable", func(t *testing.T) {
			e := orderflowtest.NewStocked(t)
			o := e.Order()
			e.Exec(`UPDATE orders SET status = $2, paid_at = now() WHERE id = $1`, o.OrderID, status)
			before := claimRowOf(t, e, o.OrderID)
			if _, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{}); !errors.Is(err, orderflow.ErrClaimNotAllowed) {
				t.Fatalf("error = %v, want ErrClaimNotAllowed", err)
			}
			if after := claimRowOf(t, e, o.OrderID); after.Status != before.Status || after.Count != 0 || !after.ExpiresAt.Equal(before.ExpiresAt) {
				t.Errorf("a refused claim changed the order: %+v", after)
			}
		})
	}
	t.Run("[PAY-13] an unknown token is not found", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		if _, err := e.Flow.ClaimPayment(e.Ctx, "nope", orderflow.ClaimInput{}); !errors.Is(err, orderflow.ErrNotFound) {
			t.Errorf("error = %v, want ErrNotFound", err)
		}
	})
	t.Run("[PAY-13] an over-long sender name is a validation error", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		long := make([]byte, 101)
		for i := range long {
			long[i] = 'a'
		}
		if _, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{SenderName: string(long)}); !errors.Is(err, orderflow.ErrValidation) {
			t.Errorf("error = %v, want ErrValidation", err)
		}
		if got := claimRowOf(t, e, o.OrderID); got.Status != "AWAITING_PAYMENT" {
			t.Errorf("status = %s", got.Status)
		}
	})
}

func TestClaimOnExpiredOnlyAlerts(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	e.Due(o.OrderID)
	mustExpire(t, e)
	before := claimRowOf(t, e, o.OrderID)
	reserveRows := e.Count(`SELECT count(*) FROM stock_ledger WHERE kind = 'reserve'`)
	counter := e.Counter("2026-12-22")

	v, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{SenderName: "Budi"})
	if err != nil {
		t.Fatalf("ClaimPayment on EXPIRED: %v", err)
	}
	after := claimRowOf(t, e, o.OrderID)
	if after.Status != "EXPIRED" || v.Status != orders.Expired {
		t.Errorf("[PAY-13] status = %s (view %s), want EXPIRED", after.Status, v.Status)
	}
	if got := e.Mail.Of("alert_claim"); len(got) != 1 || got[0].OrderNumber != o.OrderNumber || got[0].TransferAmount != o.TransferAmountIDR {
		t.Errorf("[PAY-13] alerts = %+v, want one for the order", got)
	}
	if !after.ExpiresAt.Equal(before.ExpiresAt) || after.ExtendedAt != nil {
		t.Errorf("[PAY-15] a claim on EXPIRED must not extend: expires %v -> %v", before.ExpiresAt, after.ExpiresAt)
	}
	if got := e.Count(`SELECT count(*) FROM stock_ledger WHERE kind = 'reserve'`); got != reserveRows {
		t.Errorf("[PAY-15] a claim on EXPIRED reserved stock: %d -> %d", reserveRows, got)
	}
	if e.Counter("2026-12-22") != counter {
		t.Errorf("[PAY-15] a claim on EXPIRED took a daily slot")
	}
	if got := e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND actor = 'BUYER' AND to_status = 'PAYMENT_REVIEW'`, o.OrderID); got != 0 {
		t.Errorf("[PAY-13] a claim on EXPIRED wrote a status log")
	}
	if after.Count != 1 {
		t.Errorf("claim_count = %d, want 1", after.Count)
	}
	t.Run("[PAY-14] the spacing and limit apply to alert-only claims too", func(t *testing.T) {
		if _, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{}); !errors.Is(err, orderflow.ErrClaimTooSoon) {
			t.Errorf("error = %v, want ErrClaimTooSoon", err)
		}
		if got := len(e.Mail.Of("alert_claim")); got != 1 {
			t.Errorf("alerts = %d, want still 1", got)
		}
	})
}

func TestClaimAfterDeadlineIsAlertOnly(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	e.Clk.Set(o.ExpiresAt.Add(-time.Second))
	claim(t, e, o.TrackingToken)
	if got := claimRowOf(t, e, o.OrderID).Status; got != "PAYMENT_REVIEW" {
		t.Fatalf("[PAY-15] one second before the deadline: status = %s, want PAYMENT_REVIEW", got)
	}

	o2 := e.Order()
	e.Clk.Set(o2.ExpiresAt)
	v := claim(t, e, o2.TrackingToken)
	r := claimRowOf(t, e, o2.OrderID)
	if r.Status != "AWAITING_PAYMENT" || v.Status != orders.AwaitingPayment || !r.ExpiresAt.Equal(o2.ExpiresAt) {
		t.Errorf("[PAY-15] at the deadline: status=%s expires=%v, want an alert-only claim that leaves the order to the sweep", r.Status, r.ExpiresAt)
	}
	if got := len(e.Mail.Of("alert_claim")); got != 1 {
		t.Errorf("[PAY-13] alerts = %d, want 1", got)
	}
	if got := mustExpire(t, e); got < 1 || e.Status(o2.OrderID) != "EXPIRED" {
		t.Errorf("[ORD-03] the sweep must still expire the order (expired=%d status=%s)", got, e.Status(o2.OrderID))
	}
}

func TestUndoClaim(t *testing.T) {
	setup := func(t *testing.T) (*orderflowtest.Env, string, uuid.UUID, time.Time) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		claim(t, e, o.TrackingToken)
		return e, o.TrackingToken, o.OrderID, e.Clk.Now()
	}
	for _, c := range []struct {
		name    string
		after   time.Duration
		allowed bool
	}{
		{"179 seconds", 179 * time.Second, true},
		{"180 seconds", 180 * time.Second, true},
		{"181 seconds", 181 * time.Second, false},
	} {
		t.Run("[PAY-17] undo after "+c.name, func(t *testing.T) {
			e, token, id, claimedAt := setup(t)
			e.Clk.Set(claimedAt.Add(c.after))
			v, err := e.Flow.UndoClaim(e.Ctx, token)
			r := claimRowOf(t, e, id)
			if c.allowed {
				if err != nil || r.Status != "AWAITING_PAYMENT" || v.Status != orders.AwaitingPayment || r.UndoneAt == nil {
					t.Errorf("err=%v status=%s undone=%v", err, r.Status, r.UndoneAt)
				}
				return
			}
			if !errors.Is(err, orderflow.ErrUndoNotAllowed) || r.Status != "PAYMENT_REVIEW" || r.UndoneAt != nil {
				t.Errorf("err=%v status=%s undone=%v, want a refused undo", err, r.Status, r.UndoneAt)
			}
		})
	}

	t.Run("[PAY-17] undo keeps the extension and the claim count and logs the buyer", func(t *testing.T) {
		e, token, id, _ := setup(t)
		before := claimRowOf(t, e, id)
		if _, err := e.Flow.UndoClaim(e.Ctx, token); err != nil {
			t.Fatal(err)
		}
		after := claimRowOf(t, e, id)
		if !after.ExpiresAt.Equal(before.ExpiresAt) || after.Count != 1 {
			t.Errorf("expires %v -> %v, count %d", before.ExpiresAt, after.ExpiresAt, after.Count)
		}
		if got := e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND from_status = 'PAYMENT_REVIEW' AND to_status = 'AWAITING_PAYMENT' AND actor = 'BUYER' AND note = ''`, id); got != 1 {
			t.Errorf("undo log rows = %d, want 1", got)
		}
	})
	t.Run("[PAY-17] a second undo is refused even inside the window", func(t *testing.T) {
		e, token, id, _ := setup(t)
		if _, err := e.Flow.UndoClaim(e.Ctx, token); err != nil {
			t.Fatal(err)
		}
		e.Clk.Advance(10 * time.Minute)
		claim(t, e, token)
		if _, err := e.Flow.UndoClaim(e.Ctx, token); !errors.Is(err, orderflow.ErrUndoNotAllowed) {
			t.Errorf("second undo error = %v, want ErrUndoNotAllowed", err)
		}
		if got := claimRowOf(t, e, id).Status; got != "PAYMENT_REVIEW" {
			t.Errorf("status = %s, want PAYMENT_REVIEW", got)
		}
		v := mustTrack(t, e, token)
		if v.Claim.CanUndo || v.Claim.UndoDeadline != nil {
			t.Errorf("claim state offers an undo that would be refused: %+v", v.Claim)
		}
	})
	t.Run("[PAY-17][E-18] undo after the admin approved is refused", func(t *testing.T) {
		e, token, id, _ := setup(t)
		e.Exec(`UPDATE orders SET status = 'PAID', paid_at = now() WHERE id = $1`, id)
		if _, err := e.Flow.UndoClaim(e.Ctx, token); !errors.Is(err, orderflow.ErrUndoNotAllowed) {
			t.Errorf("error = %v, want ErrUndoNotAllowed", err)
		}
		if got := claimRowOf(t, e, id).Status; got != "PAID" {
			t.Errorf("status = %s, want PAID", got)
		}
	})
	t.Run("[PAY-17] undo after the admin returned the order is refused", func(t *testing.T) {
		e, token, id, _ := setup(t)
		adminReturn(t, e, id)
		if _, err := e.Flow.UndoClaim(e.Ctx, token); !errors.Is(err, orderflow.ErrUndoNotAllowed) {
			t.Errorf("error = %v, want ErrUndoNotAllowed", err)
		}
	})
	t.Run("[PAY-17] undo without a claim is refused", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		if _, err := e.Flow.UndoClaim(e.Ctx, o.TrackingToken); !errors.Is(err, orderflow.ErrUndoNotAllowed) {
			t.Errorf("error = %v, want ErrUndoNotAllowed", err)
		}
	})
	t.Run("[PAY-17] the window follows claim_undo_seconds", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		e.Update(settings.Patch{ClaimUndoSeconds: ptr(60)})
		o := e.Order()
		claim(t, e, o.TrackingToken)
		e.Clk.Advance(61 * time.Second)
		if _, err := e.Flow.UndoClaim(e.Ctx, o.TrackingToken); !errors.Is(err, orderflow.ErrUndoNotAllowed) {
			t.Errorf("error = %v, want ErrUndoNotAllowed after 61s with a 60s window", err)
		}
	})
	t.Run("[PAY-17] an unknown token is not found", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		if _, err := e.Flow.UndoClaim(e.Ctx, "nope"); !errors.Is(err, orderflow.ErrNotFound) {
			t.Errorf("error = %v, want ErrNotFound", err)
		}
	})
}

func TestClaimStateOverTime(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	claimedAt := e.Clk.Now()
	claim(t, e, o.TrackingToken)

	e.Clk.Set(claimedAt.Add(180 * time.Second))
	if c := mustTrack(t, e, o.TrackingToken).Claim; !c.CanUndo || c.UndoDeadline == nil || !c.UndoDeadline.Equal(claimedAt.Add(180*time.Second)) {
		t.Errorf("[PAY-17] at 180s: %+v, want an undo until the deadline", c)
	}
	e.Clk.Set(claimedAt.Add(181 * time.Second))
	if c := mustTrack(t, e, o.TrackingToken).Claim; c.CanUndo || c.UndoDeadline != nil {
		t.Errorf("[PAY-17] at 181s: %+v, want no undo", c)
	}

	adminReturn(t, e, o.OrderID)
	if c := mustTrack(t, e, o.TrackingToken).Claim; c.CanClaim || c.NextClaimAt == nil || !c.NextClaimAt.Equal(claimedAt.Add(10*time.Minute)) {
		t.Errorf("[PAY-14] right after the return: %+v, want next claim at claimed+10m", c)
	}
	e.Clk.Set(claimedAt.Add(10 * time.Minute))
	if c := mustTrack(t, e, o.TrackingToken).Claim; !c.CanClaim || c.NextClaimAt != nil || c.ClaimCount != 1 {
		t.Errorf("[PAY-14] after 10 minutes: %+v, want claimable again", c)
	}
}

func TestClaimStateOnExpired(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	e.Due(o.OrderID)
	mustExpire(t, e)
	if c := mustTrack(t, e, o.TrackingToken).Claim; !c.CanClaim || c.CanUndo {
		t.Errorf("[PAY-13] EXPIRED claim state = %+v, want claimable (alert only) without undo", c)
	}
}

func TestClaimAlert(t *testing.T) {
	alerts := func(t *testing.T, e *orderflowtest.Env) int {
		t.Helper()
		n, err := e.Flow.AlertClaims(e.Ctx)
		if err != nil {
			t.Fatalf("AlertClaims: %v", err)
		}
		return n
	}

	t.Run("[NTF-09] no alert inside the undo window, one right after, never twice", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		claim(t, e, o.TrackingToken)
		claimedAt := e.Clk.Now()
		e.Clk.Set(claimedAt.Add(180 * time.Second))
		if n := alerts(t, e); n != 0 || len(e.Mail.Of("alert_claim")) != 0 {
			t.Fatalf("alerted %d at 180s, want 0 (the buyer may still undo)", n)
		}
		e.Clk.Set(claimedAt.Add(181 * time.Second))
		if n := alerts(t, e); n != 1 {
			t.Fatalf("alerted %d at 181s, want 1", n)
		}
		got := e.Mail.Of("alert_claim")
		if len(got) != 1 || got[0].OrderNumber != o.OrderNumber || got[0].TransferAmount != o.TransferAmountIDR {
			t.Errorf("alerts = %+v", got)
		}
		if claimRowOf(t, e, o.OrderID).AlertAt == nil {
			t.Error("claim_alert_sent_at not set")
		}
		e.Clk.Advance(time.Hour)
		if n := alerts(t, e); n != 0 || len(e.Mail.Of("alert_claim")) != 1 {
			t.Errorf("second pass alerted %d (total %d), want no repeat", n, len(e.Mail.Of("alert_claim")))
		}
	})
	t.Run("[E-15] a claim that was undone never alerts", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		claim(t, e, o.TrackingToken)
		e.Clk.Advance(60 * time.Second)
		if _, err := e.Flow.UndoClaim(e.Ctx, o.TrackingToken); err != nil {
			t.Fatal(err)
		}
		e.Clk.Advance(time.Hour)
		if n := alerts(t, e); n != 0 || len(e.Mail.Of("alert_claim")) != 0 {
			t.Errorf("alerted %d for an undone claim", n)
		}
	})
	t.Run("[E-15] a new claim after an undo alerts after its own window", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		claim(t, e, o.TrackingToken)
		if _, err := e.Flow.UndoClaim(e.Ctx, o.TrackingToken); err != nil {
			t.Fatal(err)
		}
		e.Clk.Advance(10 * time.Minute)
		claim(t, e, o.TrackingToken)
		e.Clk.Advance(181 * time.Second)
		if n := alerts(t, e); n != 1 {
			t.Errorf("alerted %d, want 1 for the second claim", n)
		}
	})
	t.Run("[E-18] no alert once the admin has approved", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		claim(t, e, o.TrackingToken)
		e.Exec(`UPDATE orders SET status = 'PAID', paid_at = now() WHERE id = $1`, o.OrderID)
		e.Clk.Advance(time.Hour)
		if n := alerts(t, e); n != 0 {
			t.Errorf("alerted %d for a PAID order", n)
		}
	})
	t.Run("[NTF-09] a claim after an alerted one alerts again (the flag is per claim)", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		claim(t, e, o.TrackingToken)
		e.Clk.Advance(181 * time.Second)
		if n := alerts(t, e); n != 1 {
			t.Fatalf("first alert count = %d", n)
		}
		adminReturn(t, e, o.OrderID)
		e.Clk.Advance(10 * time.Minute)
		claim(t, e, o.TrackingToken)
		e.Clk.Advance(181 * time.Second)
		if n := alerts(t, e); n != 1 || len(e.Mail.Of("alert_claim")) != 2 {
			t.Errorf("second claim: alerted %d (total %d), want 1 (total 2)", n, len(e.Mail.Of("alert_claim")))
		}
	})
	t.Run("[NTF-09] a failing alert is not repeated and does not fail the pass", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		e.Mail.SetFail(errors.New("telegram down"))
		o := e.Order()
		claim(t, e, o.TrackingToken)
		e.Clk.Advance(181 * time.Second)
		if n := alerts(t, e); n != 1 {
			t.Errorf("alerted %d, want 1", n)
		}
		if claimRowOf(t, e, o.OrderID).AlertAt == nil {
			t.Error("claim_alert_sent_at must be set even when sending failed (the outbox keeps the failure for resend, NTF-05)")
		}
	})
}

func TestClaimConcurrent(t *testing.T) {
	t.Run("[PAY-13] ten parallel claims: exactly one wins, one extension, one log row", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		var won atomic.Int64
		errs := orderflowtest.Parallel(10, func(int) error {
			_, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{})
			if err == nil {
				won.Add(1)
			}
			return err
		})
		for _, err := range errs {
			if err != nil && !errors.Is(err, orderflow.ErrClaimNotAllowed) {
				t.Errorf("unexpected error: %v", err)
			}
		}
		r := claimRowOf(t, e, o.OrderID)
		if won.Load() != 1 || r.Count != 1 || r.Status != "PAYMENT_REVIEW" || !r.ExpiresAt.Equal(o.ExpiresAt.Add(6*time.Hour)) {
			t.Errorf("won=%d count=%d status=%s expires=%v", won.Load(), r.Count, r.Status, r.ExpiresAt)
		}
		if got := e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'PAYMENT_REVIEW'`, o.OrderID); got != 1 {
			t.Errorf("claim log rows = %d, want 1", got)
		}
	})
	t.Run("[PAY-17] ten parallel undos: exactly one wins", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		claim(t, e, o.TrackingToken)
		var won atomic.Int64
		for _, err := range orderflowtest.Parallel(10, func(int) error {
			_, err := e.Flow.UndoClaim(e.Ctx, o.TrackingToken)
			if err == nil {
				won.Add(1)
			}
			return err
		}) {
			if err != nil && !errors.Is(err, orderflow.ErrUndoNotAllowed) {
				t.Errorf("unexpected error: %v", err)
			}
		}
		if won.Load() != 1 {
			t.Errorf("undos won = %d, want 1", won.Load())
		}
		if got := e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND from_status = 'PAYMENT_REVIEW' AND to_status = 'AWAITING_PAYMENT'`, o.OrderID); got != 1 {
			t.Errorf("undo log rows = %d, want 1", got)
		}
	})
	t.Run("[NTF-09] five parallel alert passes alert once", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		claim(t, e, o.TrackingToken)
		e.Clk.Advance(181 * time.Second)
		for _, err := range orderflowtest.Parallel(5, func(int) error { _, err := e.Flow.AlertClaims(e.Ctx); return err }) {
			if err != nil {
				t.Fatal(err)
			}
		}
		if got := len(e.Mail.Of("alert_claim")); got != 1 {
			t.Errorf("alerts = %d, want 1", got)
		}
		_ = o
	})
	t.Run("[ORD-03][PAY-15] claim racing the expiry sweep leaves a consistent order", func(t *testing.T) {
		e := orderflowtest.New(t)
		e.Roasted(e.Gayo, 20000, orderflowtest.Date(2026, 12, 20))
		const n = 12
		toks := make([]string, n)
		ids := make([]uuid.UUID, n)
		for i := range n {
			o := e.Order()
			toks[i], ids[i] = o.TrackingToken, o.OrderID
		}
		// Every order is due the moment the clock reaches its deadline; claims and the sweep fire together.
		e.Clk.Set(e.Clk.Now().Add(24 * time.Hour))
		orderflowtest.Parallel(n+1, func(i int) error {
			if i == n {
				_, err := e.Flow.ExpireDue(e.Ctx)
				return err
			}
			_, err := e.Flow.ClaimPayment(e.Ctx, toks[i], orderflow.ClaimInput{})
			return err
		})
		for i, id := range ids {
			r := claimRowOf(t, e, id)
			rel, _, _ := e.Ledger(id, "release")
			switch r.Status {
			case "EXPIRED":
				if rel != 1 {
					t.Errorf("order %d EXPIRED with %d release rows, want 1", i, rel)
				}
			default:
				t.Errorf("order %d is %s after its deadline, want EXPIRED (a claim at the deadline must not rescue it)", i, r.Status)
			}
		}
		if got := e.Counter("2026-12-22"); got != 0 {
			t.Errorf("counter = %d, want 0", got)
		}
	})
}
