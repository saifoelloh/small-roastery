package notify

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/dbgen"
)

const maxStoredErrRunes = 200

// PostgresOutbox is the OutboxStore backed by notification_outbox. An entry with a
// recipient is a Message; one without is an Alert (its text lives in body_text).
type PostgresOutbox struct {
	q *dbgen.Queries
}

func NewPostgresOutbox(pool *pgxpool.Pool) *PostgresOutbox {
	return &PostgresOutbox{q: dbgen.New(pool)}
}

func clipErr(s string) string {
	if r := []rune(s); len(r) > maxStoredErrRunes {
		return string(r[:maxStoredErrRunes])
	}
	return s
}

func sentAt(status string) pgtype.Timestamptz {
	if status != StatusSent {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: time.Now(), Valid: true}
}

func (s *PostgresOutbox) Add(ctx context.Context, e OutboxEntry) (int64, error) {
	p := dbgen.InsertOutboxParams{
		Kind: e.Kind, Ref: e.Ref, Status: e.Status, Attempts: int32(e.Attempts),
		Error: clipErr(e.Error), SentAt: sentAt(e.Status),
	}
	switch {
	case e.Message != nil && e.Message.To != "":
		p.Recipient, p.Subject, p.BodyText, p.BodyHtml = e.Message.To, e.Message.Subject, e.Message.TextBody, e.Message.HTMLBody
	case e.Alert != nil && e.Message == nil:
		p.BodyText = e.Alert.Text
	default:
		return 0, errors.New("notify: outbox entry needs a message with recipient or an alert")
	}
	id, err := s.q.InsertOutbox(ctx, p)
	if err != nil {
		return 0, fmt.Errorf("notify: insert outbox %s %s: %w", e.Kind, e.Ref, err)
	}
	return id, nil
}

func (s *PostgresOutbox) Get(ctx context.Context, id int64) (OutboxEntry, error) {
	row, err := s.q.GetOutbox(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return OutboxEntry{}, ErrNotFound
	}
	if err != nil {
		return OutboxEntry{}, fmt.Errorf("notify: get outbox %d: %w", id, err)
	}
	return entryFromRow(row.ID, row.Kind, row.Ref, row.Recipient, row.Subject, row.BodyText, row.BodyHtml, row.Status, row.Attempts, row.Error), nil
}

func (s *PostgresOutbox) Update(ctx context.Context, id int64, status, errMsg string, attempts int) error {
	n, err := s.q.UpdateOutbox(ctx, dbgen.UpdateOutboxParams{
		ID: id, Status: status, Error: clipErr(errMsg), Attempts: int32(attempts), SentAt: time.Now(),
	})
	if err != nil {
		return fmt.Errorf("notify: update outbox %d: %w", id, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// List returns the newest entries first (dev outbox page).
func (s *PostgresOutbox) List(ctx context.Context, limit int) ([]OutboxEntry, error) {
	rows, err := s.q.ListOutbox(ctx, int32(limit))
	if err != nil {
		return nil, fmt.Errorf("notify: list outbox: %w", err)
	}
	out := make([]OutboxEntry, len(rows))
	for i, r := range rows {
		out[i] = entryFromRow(r.ID, r.Kind, r.Ref, r.Recipient, r.Subject, r.BodyText, r.BodyHtml, r.Status, r.Attempts, r.Error)
	}
	return out, nil
}

func entryFromRow(id int64, kind, ref, recipient, subject, text, html, status string, attempts int32, errMsg string) OutboxEntry {
	e := OutboxEntry{ID: id, Kind: kind, Ref: ref, Status: status, Attempts: int(attempts), Error: errMsg}
	if recipient != "" {
		e.Message = &Message{To: recipient, Subject: subject, TextBody: text, HTMLBody: html, Kind: kind, Ref: ref}
	} else {
		e.Alert = &Alert{Kind: kind, Ref: ref, Text: text}
	}
	return e
}
