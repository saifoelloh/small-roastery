// Package inventory owns green lots, roast batches, and the append-only roasted-stock ledger (grams).
package inventory

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrInvalid      = errors.New("invalid input")
	ErrConflict     = errors.New("conflict")
	ErrLotExceeded  = errors.New("batches exceed the green lot weight") // always wrapped together with ErrConflict
	ErrInsufficient = errors.New("insufficient stock")
	ErrAlreadyHeld  = errors.New("order already holds stock") // always wrapped together with ErrConflict
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Input limits (CAT-13 style); the database repeats them as CHECK constraints.
const (
	maxSupplier    = 120
	maxNote        = 500
	maxProfile     = 120
	maxLotG        = 10_000_000
	maxPricePerKg  = 100_000_000
	maxBatchG      = 1_000_000
	maxAdjustG     = 1_000_000
	minReason      = 3
	maxReason      = 300
	defaultPage    = 20
	maxPageSize    = 100
	defaultShrinkB = 1500
)

const (
	StatusPlanned   = "PLANNED"
	StatusRoasted   = "ROASTED"
	StatusCancelled = "CANCELLED"
)

// LotInput are the editable fields of a green lot. Dates carry only year, month, and day.
type LotInput struct {
	Supplier      string
	WeightG       int
	PricePerKgIDR int64
	ReceivedAt    time.Time
	Note          string
}

type Lot struct {
	LotInput
	ID         uuid.UUID
	CommittedG int
	RemainingG int
	CreatedAt  time.Time
}

type LotPage struct {
	Items          []Lot
	Total          int
	Page, PageSize int
}

type BatchPlan struct {
	LotID      uuid.UUID
	ProductID  uuid.UUID
	GreenG     int
	Profile    string
	PlannedFor time.Time
}

type Batch struct {
	ID               uuid.UUID
	LotID            uuid.UUID
	ProductID        uuid.UUID
	ProductName      string
	Status           string
	GreenG           int
	ExpectedRoastedG int
	RoastedG         *int
	ShrinkPctActual  *float64 // percent with two decimals
	RoastDate        *time.Time
	Profile          string
	PlannedFor       time.Time
	CreatedAt        time.Time

	CostIDR             int64  // green cost, see BatchCost
	CostPerKgRoastedIDR *int64 // nil until the batch is roasted, see CostPerKgRoasted
}

type BatchFilter struct {
	Status         string
	LotID          *uuid.UUID
	ProductID      *uuid.UUID
	Page, PageSize int // 0 means defaults (1, 20)
}

type BatchPage struct {
	Items          []Batch
	Total          int
	Page, PageSize int
}

// Stock is the ledger balance of one batch; ReservedG = OnHandG - AvailableG.
type Stock struct {
	BatchID                        uuid.UUID
	OnHandG, ReservedG, AvailableG int
}

type LotLine struct {
	LotID                           uuid.UUID
	Supplier                        string
	ReceivedAt                      time.Time
	WeightG, CommittedG, RemainingG int
}

type BatchLine struct {
	BatchID                        uuid.UUID
	ProductID                      uuid.UUID
	ProductName                    string
	RoastDate                      time.Time
	GreenG, RoastedG               int
	OnHandG, ReservedG, AvailableG int
	ShrinkPctActual                *float64
	CostIDR, CostPerKgRoastedIDR   int64
}

type Report struct {
	Lots    []LotLine
	Batches []BatchLine
}

// Need is grams of one product an order wants.
type Need struct {
	ProductID uuid.UUID
	Grams     int
}

// Allocation is grams taken from one batch for an order.
type Allocation struct {
	ProductID uuid.UUID
	BatchID   uuid.UUID
	Grams     int
}

// Shortage is one product that could not be served in full.
type Shortage struct {
	ProductID  uuid.UUID
	RequestedG int
	AvailableG int
}

// InsufficientError is returned by Reserve; errors.Is(err, ErrInsufficient) matches it.
type InsufficientError struct{ Shortages []Shortage }

func (e *InsufficientError) Error() string {
	return fmt.Sprintf("%v: %d product(s) short", ErrInsufficient, len(e.Shortages))
}
func (e *InsufficientError) Is(target error) bool { return target == ErrInsufficient }
