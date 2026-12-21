package notify_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"smallroastery/internal/notify"
	"smallroastery/internal/testutil"
)

func outboxImpls(t *testing.T) map[string]notify.OutboxStore {
	t.Helper()
	return map[string]notify.OutboxStore{
		"memory":   notify.NewMemoryOutbox(),
		"postgres": notify.NewPostgresOutbox(testutil.NewMigratedDB(t)),
	}
}

func TestOutboxContract_NTF05(t *testing.T) {
	ctx := context.Background()
	msg := &notify.Message{To: "budi@example.com", Subject: "Pesanan SR-1", TextBody: "teks", HTMLBody: "<p>html</p>", Kind: notify.KindOrderCreated, Ref: "SR-1"}
	for name, s := range outboxImpls(t) {
		t.Run(name, func(t *testing.T) {
			t.Run("message round-trips", func(t *testing.T) {
				id, err := s.Add(ctx, notify.OutboxEntry{Kind: msg.Kind, Ref: msg.Ref, Status: notify.StatusFailed, Error: "boom", Attempts: 1, Message: msg})
				if err != nil {
					t.Fatal(err)
				}
				got, err := s.Get(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				if got.ID != id || got.Kind != msg.Kind || got.Ref != "SR-1" || got.Status != notify.StatusFailed || got.Error != "boom" || got.Attempts != 1 {
					t.Fatalf("meta: %+v", got)
				}
				if got.Message == nil || *got.Message != *msg || got.Alert != nil {
					t.Fatalf("message: %+v alert %+v", got.Message, got.Alert)
				}
			})
			t.Run("alert round-trips and has no message", func(t *testing.T) {
				a := &notify.Alert{Kind: notify.KindAlertNewOrder, Ref: "SR-2", Text: "Pesanan baru SR-2"}
				id, err := s.Add(ctx, notify.OutboxEntry{Kind: a.Kind, Ref: a.Ref, Status: notify.StatusSent, Attempts: 1, Alert: a})
				if err != nil {
					t.Fatal(err)
				}
				got, err := s.Get(ctx, id)
				if err != nil {
					t.Fatal(err)
				}
				if got.Alert == nil || *got.Alert != *a || got.Message != nil || got.Status != notify.StatusSent {
					t.Fatalf("alert entry: %+v", got)
				}
			})
			t.Run("ids are distinct", func(t *testing.T) {
				a, _ := s.Add(ctx, notify.OutboxEntry{Kind: msg.Kind, Ref: "x", Status: notify.StatusSent, Message: msg})
				b, _ := s.Add(ctx, notify.OutboxEntry{Kind: msg.Kind, Ref: "y", Status: notify.StatusSent, Message: msg})
				if a == b {
					t.Fatalf("same id %d", a)
				}
			})
			t.Run("update changes status, error and attempts only", func(t *testing.T) {
				id, _ := s.Add(ctx, notify.OutboxEntry{Kind: msg.Kind, Ref: "SR-3", Status: notify.StatusFailed, Error: "x", Attempts: 1, Message: msg})
				if err := s.Update(ctx, id, notify.StatusSent, "", 2); err != nil {
					t.Fatal(err)
				}
				got, _ := s.Get(ctx, id)
				if got.Status != notify.StatusSent || got.Error != "" || got.Attempts != 2 || got.Ref != "SR-3" || got.Message == nil || got.Message.Subject != msg.Subject {
					t.Fatalf("after update: %+v", got)
				}
			})
			t.Run("unknown id gives ErrNotFound", func(t *testing.T) {
				if _, err := s.Get(ctx, 987654); !errors.Is(err, notify.ErrNotFound) {
					t.Fatalf("Get err = %v", err)
				}
				if err := s.Update(ctx, 987654, notify.StatusSent, "", 1); !errors.Is(err, notify.ErrNotFound) {
					t.Fatalf("Update err = %v", err)
				}
			})
		})
	}
}

func TestPostgresOutbox_NTF05(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)
	s := notify.NewPostgresOutbox(pool)
	msg := &notify.Message{To: "a@example.com", Subject: "s", TextBody: "t", Kind: notify.KindShipped, Ref: "SR-9"}

	t.Run("invalid status is rejected by the database", func(t *testing.T) {
		if _, err := s.Add(ctx, notify.OutboxEntry{Kind: msg.Kind, Ref: "r", Status: "PENDING", Message: msg}); err == nil {
			t.Fatal("status PENDING accepted")
		}
		id, _ := s.Add(ctx, notify.OutboxEntry{Kind: msg.Kind, Ref: "r", Status: notify.StatusFailed, Message: msg})
		if err := s.Update(ctx, id, "BOGUS", "", 1); err == nil {
			t.Fatal("update to BOGUS accepted")
		}
	})
	t.Run("entry with neither message nor alert is rejected", func(t *testing.T) {
		if _, err := s.Add(ctx, notify.OutboxEntry{Kind: "K", Ref: "r", Status: notify.StatusSent}); err == nil {
			t.Fatal("empty entry accepted")
		}
	})
	t.Run("long error is cut to 200 characters", func(t *testing.T) {
		id, _ := s.Add(ctx, notify.OutboxEntry{Kind: msg.Kind, Ref: "r", Status: notify.StatusFailed, Message: msg})
		if err := s.Update(ctx, id, notify.StatusFailed, strings.Repeat("é", 500), 2); err != nil {
			t.Fatal(err)
		}
		got, _ := s.Get(ctx, id)
		if n := len([]rune(got.Error)); n != 200 {
			t.Fatalf("error length = %d", n)
		}
	})
	t.Run("sent_at is set only when SENT", func(t *testing.T) {
		id, _ := s.Add(ctx, notify.OutboxEntry{Kind: msg.Kind, Ref: "r", Status: notify.StatusFailed, Message: msg})
		var sentAt *string
		q := `SELECT sent_at::text FROM notification_outbox WHERE id=$1`
		if err := pool.QueryRow(ctx, q, id).Scan(&sentAt); err != nil || sentAt != nil {
			t.Fatalf("failed entry sent_at=%v err=%v", sentAt, err)
		}
		_ = s.Update(ctx, id, notify.StatusSent, "", 2)
		if err := pool.QueryRow(ctx, q, id).Scan(&sentAt); err != nil || sentAt == nil {
			t.Fatalf("sent entry sent_at=%v err=%v", sentAt, err)
		}
	})
	t.Run("List returns newest first and respects limit", func(t *testing.T) {
		s := notify.NewPostgresOutbox(testutil.NewMigratedDB(t))
		for _, ref := range []string{"A", "B", "C"} {
			_, _ = s.Add(ctx, notify.OutboxEntry{Kind: msg.Kind, Ref: ref, Status: notify.StatusSent, Message: msg})
		}
		got, err := s.List(ctx, 2)
		if err != nil || len(got) != 2 || got[0].Ref != "C" || got[1].Ref != "B" {
			t.Fatalf("list = %+v err %v", got, err)
		}
	})
}

func TestNotifierWithPostgresOutbox_NTF05(t *testing.T) {
	ctx := context.Background()
	m, a := notify.NewFakeMailer(), notify.NewFakeAlerter()
	s := notify.NewPostgresOutbox(testutil.NewMigratedDB(t))
	n := notify.NewNotifier(m, a, s, "admin@example.com")

	m.SetFail(errors.New("smtp down"))
	if err := n.SendOrderCreated(ctx, sample("id")); err != nil {
		t.Fatalf("mailer failure must not propagate: %v", err)
	}
	e, err := s.Get(ctx, 1)
	if err != nil || e.Status != notify.StatusFailed || e.Error != "smtp down" || e.Message == nil || e.Message.To != "budi@example.com" {
		t.Fatalf("recorded entry: %+v err %v", e, err)
	}
	if err := n.Resend(ctx, 1); err == nil {
		t.Fatal("resend while mailer still down must fail")
	}
	m.SetFail(nil)
	if err := n.Resend(ctx, 1); err != nil {
		t.Fatal(err)
	}
	e, _ = s.Get(ctx, 1)
	if e.Status != notify.StatusSent || e.Attempts != 3 || len(m.Sent()) != 1 {
		t.Fatalf("after resend: %+v sent %d", e, len(m.Sent()))
	}
	if err := n.Resend(ctx, 1); err == nil {
		t.Fatal("SENT entry must not be resent")
	}
	if err := n.AlertNewOrder(ctx, sample("id")); err != nil {
		t.Fatal(err)
	}
	al, _ := s.Get(ctx, 2)
	if al.Alert == nil || al.Message != nil {
		t.Fatalf("alert entry: %+v", al)
	}
}
