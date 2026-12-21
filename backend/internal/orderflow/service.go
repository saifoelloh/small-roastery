// Package orderflow runs the order life cycle after checkout: expiry, tracking, payment claims and admin
// operations (TRD sections 5 and 6, ORD, PAY, CAP, DSC).
package orderflow

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/discount"
	"smallroastery/internal/inventory"
	"smallroastery/internal/notify"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
)

const (
	notifyTimeout = 10 * time.Second
	emailLang     = "id"
)

// SettingsSource is the read side of the settings module.
type SettingsSource interface {
	Get(ctx context.Context) (settings.Snapshot, error)
}

// Notifier sends post-commit emails and admin alerts; failures never undo a transition (NTF-05).
type Notifier interface {
	SendPaymentReceived(ctx context.Context, d notify.OrderEmailData) error
	SendShipped(ctx context.Context, d notify.OrderEmailData) error
	SendExpired(ctx context.Context, d notify.OrderEmailData) error
	AlertPaymentClaim(ctx context.Context, d notify.OrderEmailData) error
}

// Deps wires a Service; every field except PublicBaseURL is required.
type Deps struct {
	Pool          *pgxpool.Pool
	Clock         clock.Clock
	Settings      SettingsSource
	Inventory     *inventory.Service
	Discount      *discount.Service
	Orders        *orders.Service
	Notifier      Notifier
	PublicBaseURL string
}

type Service struct{ d Deps }

func New(d Deps) (*Service, error) {
	switch {
	case d.Pool == nil, d.Clock == nil, d.Settings == nil, d.Inventory == nil, d.Discount == nil, d.Orders == nil, d.Notifier == nil:
		return nil, errors.New("orderflow: missing dependency")
	}
	return &Service{d: d}, nil
}

// afterCommit runs a notification outside the transaction; a failure is logged without personal data.
func (s *Service) afterCommit(ctx context.Context, what, order string, send func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), notifyTimeout)
	defer cancel()
	if err := send(ctx); err != nil {
		slog.WarnContext(ctx, "order notification failed", "what", what, "order", order)
	}
}
