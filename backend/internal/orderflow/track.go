package orderflow

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"smallroastery/internal/dbgen"
	"smallroastery/internal/discount"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
	"smallroastery/internal/textutil"
)

var (
	// ErrNotFound is the one answer for an unknown token, order number or buyer detail (ORD-06, ORD-10).
	ErrNotFound   = errors.New("orderflow: order not found")
	ErrValidation = errors.New("orderflow: invalid input")
)

type ViewItem struct {
	Name                       string
	WeightG                    int
	UnitPriceIDR, LineTotalIDR int64
	Quantity                   int
}

type ShippingView struct {
	Courier, Service, Class, ETDText string
	CostIDR                          int64
}

type ShipmentView struct {
	Courier, Service, TrackingNumber string
	ShippedAt                        time.Time
}

type TimelineEntry struct {
	From      *orders.Status
	To        orders.Status
	Actor     orders.Actor
	CreatedAt time.Time
}

// ClaimState is what the buyer's page needs to show the "I have paid" and undo buttons (PAY-13..17).
type ClaimState struct {
	CanClaim, CanUndo bool
	UndoDeadline      *time.Time
	ClaimCount        int
	NextClaimAt       *time.Time
	AdminNote         *string
	Extended          bool // the payment window was already extended by a claim (claim_extended_at)
}

// View is the public order page. Personal data is masked and internal notes never appear (ORD-05).
type View struct {
	OrderNumber                                           string
	Status                                                orders.Status
	CreatedAt, ExpiresAt                                  time.Time
	PaidAt                                                *time.Time
	EstShipDate                                           *time.Time
	Items                                                 []ViewItem
	SubtotalIDR, DiscountIDR, ShippingCostIDR             int64
	UniqueCode                                            int
	TransferAmountIDR                                     int64
	BankAccounts                                          []settings.BankAccount
	Shipping                                              ShippingView
	Shipment                                              *ShipmentView
	CustomerName, PhoneMasked, EmailMasked, AddressMasked string
	Timeline                                              []TimelineEntry
	Claim                                                 ClaimState
}

// Track returns the order page for a tracking token; every miss is ErrNotFound (ORD-06).
func (s *Service) Track(ctx context.Context, token string) (View, error) {
	if token == "" || len(token) > 128 || !textutil.Clean(token, false) {
		return View{}, ErrNotFound
	}
	q := dbgen.New(s.d.Pool)
	o, err := q.GetOrderByToken(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return View{}, ErrNotFound
	}
	if err != nil {
		return View{}, fmt.Errorf("orderflow: load order by token: %w", err)
	}
	return s.buildView(ctx, q, o)
}

var last4Re = regexp.MustCompile(`^[0-9]{4}$`)

// Lookup resolves order number plus email or last four phone digits to a tracking token (ORD-10). Exactly one of
// email and phoneLast4 is required; every mismatch looks the same as an unknown order.
func (s *Service) Lookup(ctx context.Context, number, email, phoneLast4 string) (string, error) {
	number = strings.ToUpper(strings.TrimSpace(number))
	email, phoneLast4 = strings.TrimSpace(email), strings.TrimSpace(phoneLast4)
	if err := checkText("order number", number, false); err != nil {
		return "", err
	}
	switch {
	case number == "":
		return "", fmt.Errorf("%w: order number is required", ErrValidation)
	case (email == "") == (phoneLast4 == ""):
		return "", fmt.Errorf("%w: give either email or phone_last4", ErrValidation)
	}
	var wantEmail string
	if email != "" {
		var err error
		if wantEmail, err = discount.NormalizeEmail(email); err != nil {
			return "", fmt.Errorf("%w: malformed email", ErrValidation)
		}
	} else if !last4Re.MatchString(phoneLast4) {
		return "", fmt.Errorf("%w: phone_last4 must be 4 digits", ErrValidation)
	}

	id, err := dbgen.New(s.d.Pool).GetOrderIdentityByNumber(ctx, number)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("orderflow: load order by number: %w", err)
	}
	var match bool
	if email != "" {
		match = subtle.ConstantTimeCompare([]byte(wantEmail), []byte(id.EmailNormalized)) == 1
	} else {
		phone := id.PhoneE164
		match = len(phone) >= 4 && subtle.ConstantTimeCompare([]byte(phoneLast4), []byte(phone[len(phone)-4:])) == 1
	}
	if !match {
		return "", ErrNotFound
	}
	return id.TrackingToken, nil
}

func (s *Service) buildView(ctx context.Context, q *dbgen.Queries, o dbgen.Order) (View, error) {
	items, err := q.ListOrderItems(ctx, o.ID)
	if err != nil {
		return View{}, fmt.Errorf("orderflow: load items: %w", err)
	}
	logs, err := q.ListOrderStatusLogs(ctx, o.ID)
	if err != nil {
		return View{}, fmt.Errorf("orderflow: load timeline: %w", err)
	}
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return View{}, fmt.Errorf("orderflow: load settings: %w", err)
	}
	var ship struct {
		Courier string `json:"courier"`
		Service string `json:"service"`
		Class   string `json:"class"`
		CostIDR int64  `json:"cost_idr"`
		ETDText string `json:"etd_text"`
	}
	if err := json.Unmarshal(o.ShippingSnapshot, &ship); err != nil {
		return View{}, fmt.Errorf("orderflow: decode shipping snapshot of order %s: %w", o.ID, err)
	}

	v := View{
		OrderNumber: o.OrderNumber, Status: orders.Status(o.Status), CreatedAt: o.CreatedAt, ExpiresAt: o.ExpiresAt,
		SubtotalIDR: o.SubtotalIdr, DiscountIDR: o.DiscountIdr, ShippingCostIDR: o.ShippingCostIdr,
		UniqueCode: int(o.UniqueCode), TransferAmountIDR: o.TransferAmountIdr, BankAccounts: snap.BankAccounts,
		Shipping:     ShippingView{Courier: ship.Courier, Service: ship.Service, Class: ship.Class, ETDText: ship.ETDText, CostIDR: ship.CostIDR},
		CustomerName: o.CustomerName, PhoneMasked: MaskPhone(o.PhoneE164), EmailMasked: MaskEmail(o.Email), AddressMasked: maskAddress(o.AreaLabel, o.PostalCode),
	}
	if o.PaidAt.Valid {
		v.PaidAt = &o.PaidAt.Time
	}
	if o.EstShipDate.Valid {
		v.EstShipDate = &o.EstShipDate.Time
	}
	for _, it := range items {
		v.Items = append(v.Items, ViewItem{Name: it.NameSnapshot, WeightG: int(it.WeightGSnapshot), UnitPriceIDR: it.UnitPriceIdr, LineTotalIDR: it.LineTotalIdr, Quantity: int(it.Quantity)})
	}
	for _, l := range logs {
		en := TimelineEntry{To: orders.Status(l.ToStatus), Actor: orders.Actor(l.Actor), CreatedAt: l.CreatedAt}
		if l.FromStatus != nil {
			f := orders.Status(*l.FromStatus)
			en.From = &f
		}
		v.Timeline = append(v.Timeline, en)
		if en.From != nil && *en.From == orders.PaymentReview && en.To == orders.AwaitingPayment && en.Actor == orders.Admin {
			note := l.Note
			v.Claim.AdminNote = &note
		}
	}
	v.Claim = claimState(o, snap, s.d.Clock.Now(), v.Claim.AdminNote)

	sh, err := q.GetShipment(ctx, o.ID)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return View{}, fmt.Errorf("orderflow: load shipment: %w", err)
	case sh.ShippedAt.Valid:
		v.Shipment = &ShipmentView{Courier: sh.Courier, Service: sh.Service, TrackingNumber: sh.TrackingNumber, ShippedAt: sh.ShippedAt.Time}
	}
	return v, nil
}
