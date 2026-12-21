// Package notify sends transactional email and admin alerts. Failures are
// recorded in an outbox and never propagate to the order flow (NTF-05).
package notify

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// Message kinds.
const (
	KindOrderCreated      = "ORDER_CREATED"
	KindPaymentReceived   = "PAYMENT_RECEIVED"
	KindShipped           = "SHIPPED"
	KindExpired           = "EXPIRED"
	KindAlertNewOrder     = "ALERT_NEW_ORDER"
	KindAlertPaymentClaim = "ALERT_PAYMENT_CLAIM"
)

// Outbox statuses.
const (
	StatusSent   = "SENT"
	StatusFailed = "FAILED"
)

const maxErrLen = 160

// Message is one transactional email.
type Message struct {
	To, Subject, TextBody, HTMLBody string
	Kind, Ref                       string
}

// Alert is a short admin notification; it must not carry personal data.
type Alert struct {
	Kind, Ref, Text string
}

type Mailer interface {
	Send(ctx context.Context, m Message) error
}

type Alerter interface {
	Alert(ctx context.Context, a Alert) error
}

// OutboxEntry is a recorded delivery attempt. Exactly one of Message/Alert is set.
type OutboxEntry struct {
	ID       int64
	Kind     string
	Ref      string
	Status   string
	Error    string
	Attempts int
	Message  *Message
	Alert    *Alert
}

type OutboxStore interface {
	Add(ctx context.Context, e OutboxEntry) (int64, error)
	Get(ctx context.Context, id int64) (OutboxEntry, error)
	Update(ctx context.Context, id int64, status, errMsg string, attempts int) error
}

// ErrNotFound is returned by Resend for unknown outbox ids.
var ErrNotFound = errors.New("notify: outbox entry not found")

// MemoryOutbox is an in-memory OutboxStore for tests and the fake mode.
type MemoryOutbox struct {
	mu      sync.Mutex
	entries []OutboxEntry
}

func NewMemoryOutbox() *MemoryOutbox { return &MemoryOutbox{} }

func (s *MemoryOutbox) Add(_ context.Context, e OutboxEntry) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e.ID = int64(len(s.entries) + 1)
	s.entries = append(s.entries, e)
	return e.ID, nil
}

func (s *MemoryOutbox) Get(_ context.Context, id int64) (OutboxEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id < 1 || id > int64(len(s.entries)) {
		return OutboxEntry{}, ErrNotFound
	}
	return s.entries[id-1], nil
}

func (s *MemoryOutbox) Update(_ context.Context, id int64, status, errMsg string, attempts int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id < 1 || id > int64(len(s.entries)) {
		return ErrNotFound
	}
	e := &s.entries[id-1]
	e.Status, e.Error, e.Attempts = status, errMsg, attempts
	return nil
}

func (s *MemoryOutbox) List() []OutboxEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]OutboxEntry(nil), s.entries...)
}

func (s *MemoryOutbox) Count(status string) int {
	n := 0
	for _, e := range s.List() {
		if e.Status == status {
			n++
		}
	}
	return n
}

// FakeMailer records messages; SetFail makes Send return that error.
type FakeMailer struct {
	mu   sync.Mutex
	sent []Message
	fail error
}

func NewFakeMailer() *FakeMailer { return &FakeMailer{} }

func (f *FakeMailer) SetFail(err error) { f.mu.Lock(); f.fail = err; f.mu.Unlock() }

func (f *FakeMailer) Send(_ context.Context, m Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.sent = append(f.sent, m)
	return nil
}

func (f *FakeMailer) Sent() []Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Message(nil), f.sent...)
}

// FakeAlerter records alerts; SetFail makes Alert return that error.
type FakeAlerter struct {
	mu   sync.Mutex
	sent []Alert
	fail error
}

func NewFakeAlerter() *FakeAlerter { return &FakeAlerter{} }

func (f *FakeAlerter) SetFail(err error) { f.mu.Lock(); f.fail = err; f.mu.Unlock() }

func (f *FakeAlerter) Alert(_ context.Context, a Alert) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.sent = append(f.sent, a)
	return nil
}

func (f *FakeAlerter) Sent() []Alert {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Alert(nil), f.sent...)
}

// NewProviders picks adapters by PROVIDER_MODE ("" means fake).
func NewProviders(mode string) (Mailer, Alerter, error) {
	switch mode {
	case "", "fake":
		return NewFakeMailer(), NewFakeAlerter(), nil
	case "live":
		return nil, nil, errors.New("notify: live mode not enabled")
	default:
		return nil, nil, fmt.Errorf("notify: unknown provider mode %q", mode)
	}
}

// Notifier is the facade used by the order module.
type Notifier struct {
	mailer  Mailer
	alerter Alerter
	store   OutboxStore
	// adminEmail is reserved for an email alert channel.
	adminEmail string
}

func NewNotifier(m Mailer, a Alerter, s OutboxStore, adminEmail string) *Notifier {
	return &Notifier{mailer: m, alerter: a, store: s, adminEmail: adminEmail}
}

func (n *Notifier) SendOrderCreated(ctx context.Context, d OrderEmailData) error {
	return n.sendMail(ctx, KindOrderCreated, d)
}
func (n *Notifier) SendPaymentReceived(ctx context.Context, d OrderEmailData) error {
	return n.sendMail(ctx, KindPaymentReceived, d)
}
func (n *Notifier) SendShipped(ctx context.Context, d OrderEmailData) error {
	return n.sendMail(ctx, KindShipped, d)
}
func (n *Notifier) SendExpired(ctx context.Context, d OrderEmailData) error {
	return n.sendMail(ctx, KindExpired, d)
}

func (n *Notifier) AlertNewOrder(ctx context.Context, d OrderEmailData) error {
	return n.sendAlert(ctx, buildAlert(KindAlertNewOrder, d))
}
func (n *Notifier) AlertPaymentClaim(ctx context.Context, d OrderEmailData) error {
	return n.sendAlert(ctx, buildAlert(KindAlertPaymentClaim, d))
}

// Resend retries a FAILED outbox entry; SENT entries are rejected.
func (n *Notifier) Resend(ctx context.Context, id int64) error {
	e, err := n.store.Get(ctx, id)
	if err != nil {
		return fmt.Errorf("notify: resend %d: %w", id, err)
	}
	if e.Status != StatusFailed {
		return fmt.Errorf("notify: resend %d: status is %s, not %s", id, e.Status, StatusFailed)
	}
	sendErr := n.deliver(ctx, e)
	status, msg := StatusSent, ""
	if sendErr != nil {
		status, msg = StatusFailed, shorten(sendErr)
	}
	if err := n.store.Update(ctx, id, status, msg, e.Attempts+1); err != nil {
		return fmt.Errorf("notify: resend %d: update outbox: %w", id, err)
	}
	if sendErr != nil {
		return fmt.Errorf("notify: resend %d: %w", id, sendErr)
	}
	return nil
}

func (n *Notifier) deliver(ctx context.Context, e OutboxEntry) error {
	if e.Message != nil {
		return n.mailer.Send(ctx, *e.Message)
	}
	if e.Alert != nil {
		return n.alerter.Alert(ctx, *e.Alert)
	}
	return errors.New("empty outbox entry")
}

// record stores the attempt; only an outbox write failure is returned.
func (n *Notifier) record(ctx context.Context, e OutboxEntry) error {
	sendErr := n.deliver(ctx, e)
	e.Attempts = 1
	e.Status = StatusSent
	if sendErr != nil {
		e.Status, e.Error = StatusFailed, shorten(sendErr)
	}
	if _, err := n.store.Add(ctx, e); err != nil {
		return fmt.Errorf("notify: record %s %s: %w", e.Kind, e.Ref, err)
	}
	return nil
}

func (n *Notifier) sendMail(ctx context.Context, kind string, d OrderEmailData) error {
	m, err := renderEmail(kind, d)
	if err != nil {
		return fmt.Errorf("notify: render %s: %w", kind, err)
	}
	return n.record(ctx, OutboxEntry{Kind: kind, Ref: d.OrderNumber, Message: &m})
}

func (n *Notifier) sendAlert(ctx context.Context, a Alert) error {
	return n.record(ctx, OutboxEntry{Kind: a.Kind, Ref: a.Ref, Alert: &a})
}

func shorten(err error) string {
	s := err.Error()
	if len(s) > maxErrLen {
		s = s[:maxErrLen]
	}
	return s
}
