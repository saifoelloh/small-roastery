package orderflow

import (
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/orders"
)

var (
	// ErrInvalidTransition means the order is not in a status the operation starts from (409 invalid_transition).
	ErrInvalidTransition = errors.New("orderflow: operation not allowed in this status")
	// ErrOutOfStock means recover found less roasted stock than the order needs (409 out_of_stock).
	ErrOutOfStock = errors.New("orderflow: not enough stock to recover the order")
	// ErrAddressLocked means the address can no longer change (409 conflict).
	ErrAddressLocked = errors.New("orderflow: address cannot change after shipping")
)

// Action is an admin operation the state machine offers for the current status.
type Action string

const (
	ActionApprove         Action = "approve"
	ActionReturnToPending Action = "return_to_pending"
	ActionRecover         Action = "recover"
	ActionProcess         Action = "process"
	ActionShip            Action = "ship"
	ActionRefundRequired  Action = "refund_required"
	ActionRefunded        Action = "refunded"
	ActionComplete        Action = "complete"
	ActionEditShipment    Action = "edit_shipment"
	ActionEditAddress     Action = "edit_address"
)

type DuplicateRef struct {
	ID          uuid.UUID
	OrderNumber string
	Status      orders.Status
	CreatedAt   time.Time
}

type AdminTimelineEntry struct {
	TimelineEntry
	Note string
}

// AdminItem adds what the owner writes on the package label.
type AdminItem struct {
	ViewItem
	RoastDates []time.Time
}

// AdminOrder is the full, unmasked order for the admin (the buyer's note and notes of every transition included).
type AdminOrder struct {
	ID                                        uuid.UUID
	OrderNumber                               string
	Status                                    orders.Status
	CustomerName, Phone, Email                string
	Address, PostalCode, DestinationAreaID    string
	DestLat, DestLng                          *float64
	Note                                      *string
	Items                                     []AdminItem
	TotalWeightG                              int
	SubtotalIDR, DiscountIDR, ShippingCostIDR int64
	UniqueCode                                int
	TransferAmountIDR                         int64
	VoucherCode                               *string
	Shipping                                  ShippingView
	Shipment                                  *ShipmentView
	CreatedAt, ExpiresAt                      time.Time
	PaidAt, EstShipDate, PaymentClaimedAt     *time.Time
	ClaimCount                                int
	ClaimSenderName                           *string
	ClaimedTransferAt                         *time.Time
	AmountDuplicates                          []DuplicateRef
	Timeline                                  []AdminTimelineEntry
	AllowedActions                            []Action // state machine transitions
	EditActions                               []Action // field edits (edit_shipment, edit_address)
}

type Summary struct {
	ID                   uuid.UUID
	OrderNumber          string
	Status               orders.Status
	CustomerName         string
	TransferAmountIDR    int64
	ItemCount            int
	CreatedAt, ExpiresAt time.Time
	PaymentClaimedAt     *time.Time
	AmountDuplicates     []DuplicateRef
}

type ListQuery struct {
	Status   *orders.Status
	Amount   *int64
	Q        string
	Page     int
	PageSize int
}

type ListResult struct {
	Items                 []Summary
	Total, Page, PageSize int
}

type ShipmentInput struct{ Courier, Service, TrackingNumber string }

// actionFor names the admin operation behind one row of the TRD section 5 table.
func actionFor(from, to orders.Status) Action {
	switch {
	case to == orders.Paid && from == orders.Expired:
		return ActionRecover
	case to == orders.Paid:
		return ActionApprove
	case to == orders.AwaitingPayment:
		return ActionReturnToPending
	case to == orders.Processing:
		return ActionProcess
	case to == orders.Shipped:
		return ActionShip
	case to == orders.RefundRequired:
		return ActionRefundRequired
	case to == orders.Refunded:
		return ActionRefunded
	case to == orders.Completed:
		return ActionComplete
	}
	return ""
}

// canEditAddress is the one rule for address edits (ORD-12): open until the order ships.
func canEditAddress(status orders.Status) bool {
	switch status {
	case orders.AwaitingPayment, orders.PaymentReview, orders.Paid, orders.Processing:
		return true
	}
	return false
}

// canCorrectShipment is the one rule for correcting a shipment after shipping (SHP-15); from PROCESSING the
// same endpoint ships the order, which is the ship action.
func canCorrectShipment(status orders.Status) bool {
	return status == orders.Shipped || status == orders.Completed
}

// allowedActions is derived from the transition table, so the UI never duplicates the rules.
func allowedActions(status orders.Status) []Action {
	out := []Action{}
	for _, r := range orders.Rules() {
		if r.From != status || !slices.Contains(r.Actors, orders.Admin) {
			continue
		}
		if a := actionFor(r.From, r.To); !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out
}

// editActions lists the field edits the admin may make now, from the same rules the edit endpoints enforce.
func editActions(status orders.Status) []Action {
	out := []Action{}
	if canCorrectShipment(status) {
		out = append(out, ActionEditShipment)
	}
	if canEditAddress(status) {
		out = append(out, ActionEditAddress)
	}
	return out
}
