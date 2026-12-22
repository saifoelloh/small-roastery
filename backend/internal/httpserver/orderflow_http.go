package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"smallroastery/internal/api"
	"smallroastery/internal/checkout"
	"smallroastery/internal/orderflow"
)

// flowError maps order life cycle errors to the contract's codes.
func flowError(err error) error {
	switch {
	case errors.Is(err, orderflow.ErrNotFound):
		return &apiError{http.StatusNotFound, "not_found", "order not found"}
	case errors.Is(err, orderflow.ErrValidation):
		return &apiError{http.StatusBadRequest, "validation", err.Error()}
	case errors.Is(err, orderflow.ErrClaimNotAllowed):
		return &apiError{http.StatusConflict, "claim_not_allowed", "this order cannot be claimed now"}
	case errors.Is(err, orderflow.ErrClaimLimit):
		return &apiError{http.StatusConflict, "claim_limit", "the claim limit for this order is reached"}
	case errors.Is(err, orderflow.ErrClaimTooSoon):
		return &apiError{http.StatusConflict, "claim_too_soon", "wait before claiming again"}
	case errors.Is(err, orderflow.ErrUndoNotAllowed):
		return &apiError{http.StatusConflict, "undo_not_allowed", "this claim can no longer be undone"}
	case errors.Is(err, orderflow.ErrInvalidTransition):
		return &apiError{http.StatusConflict, "invalid_transition", "this action is not allowed for the order's current status"}
	case errors.Is(err, orderflow.ErrOutOfStock):
		return &apiError{http.StatusConflict, "out_of_stock", "not enough roasted stock to recover this order"}
	case errors.Is(err, orderflow.ErrAddressLocked):
		return &apiError{http.StatusConflict, "conflict", "the address can no longer change after shipping"}
	}
	return err
}

// TrackOrder serves the public order page by tracking token (ORD-05, ORD-06, ORD-11).
func (s *server) TrackOrder(ctx context.Context, req api.TrackOrderRequestObject) (api.TrackOrderResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	v, err := s.deps.Flow.Track(ctx, req.Token)
	if err != nil {
		return nil, flowError(err)
	}
	return api.TrackOrder200JSONResponse(orderView(v)), nil
}

// LookupOrder is Cek Pesanan: number plus email or last four phone digits (ORD-10).
func (s *server) LookupOrder(ctx context.Context, req api.LookupOrderRequestObject) (api.LookupOrderResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	b := req.Body
	if b == nil {
		return nil, validation("body is required")
	}
	var email, last4 string
	if b.Email != nil {
		email = *b.Email
	}
	if b.PhoneLast4 != nil {
		last4 = *b.PhoneLast4
	}
	token, err := s.deps.Flow.Lookup(ctx, b.OrderNumber, email, last4)
	if err != nil {
		return nil, flowError(err)
	}
	return api.LookupOrder200JSONResponse{TrackingToken: token}, nil
}

func orderView(v orderflow.View) api.OrderView {
	out := api.OrderView{
		OrderNumber: v.OrderNumber, Status: api.OrderStatus(v.Status), CreatedAt: v.CreatedAt, ExpiresAt: v.ExpiresAt, PaidAt: v.PaidAt,
		SubtotalIdr: v.SubtotalIDR, DiscountIdr: v.DiscountIDR, ShippingCostIdr: v.ShippingCostIDR, UniqueCode: v.UniqueCode,
		TransferAmountIdr: v.TransferAmountIDR,
		Shipping: api.ShippingSnapshotView{
			Courier: v.Shipping.Courier, Service: v.Shipping.Service, Class: api.CourierClass(v.Shipping.Class),
			CostIdr: v.Shipping.CostIDR, EtdText: v.Shipping.ETDText,
		},
		CustomerName: v.CustomerName, PhoneMasked: v.PhoneMasked, EmailMasked: v.EmailMasked, AddressMasked: v.AddressMasked,
		Items:        make([]api.OrderItemView, len(v.Items)),
		BankAccounts: make([]api.BankAccount, len(v.BankAccounts)),
		Timeline:     make([]api.TimelineEntry, len(v.Timeline)),
		Claim: api.ClaimState{
			CanClaim: v.Claim.CanClaim, CanUndo: v.Claim.CanUndo, UndoDeadline: v.Claim.UndoDeadline,
			ClaimCount: v.Claim.ClaimCount, NextClaimAt: v.Claim.NextClaimAt, AdminNote: v.Claim.AdminNote, Extended: v.Claim.Extended,
		},
	}
	if v.EstShipDate != nil {
		out.EstShipDate = &openapi_types.Date{Time: *v.EstShipDate}
	}
	if v.Shipment != nil {
		out.Shipment = &api.ShipmentView{Courier: v.Shipment.Courier, Service: v.Shipment.Service, TrackingNumber: v.Shipment.TrackingNumber, ShippedAt: v.Shipment.ShippedAt}
	}
	for i, it := range v.Items {
		out.Items[i] = api.OrderItemView{Name: it.Name, WeightG: it.WeightG, UnitPriceIdr: it.UnitPriceIDR, Quantity: it.Quantity, LineTotalIdr: it.LineTotalIDR}
	}
	for i, a := range v.BankAccounts {
		out.BankAccounts[i] = api.BankAccount{Bank: a.Bank, AccountNumber: a.AccountNumber, AccountName: a.AccountName}
	}
	for i, en := range v.Timeline {
		te := api.TimelineEntry{ToStatus: api.OrderStatus(en.To), Actor: api.Actor(en.Actor), CreatedAt: en.CreatedAt}
		if en.From != nil {
			f := api.OrderStatus(*en.From)
			te.FromStatus = &f
		}
		out.Timeline[i] = te
	}
	return out
}

// ClaimPayment is "Saya sudah bayar" (PAY-13..15).
func (s *server) ClaimPayment(ctx context.Context, req api.ClaimPaymentRequestObject) (api.ClaimPaymentResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	var in orderflow.ClaimInput
	if b := req.Body; b != nil {
		if b.SenderName != nil {
			in.SenderName = *b.SenderName
		}
		in.TransferredAt = b.TransferredAt
	}
	v, err := s.deps.Flow.ClaimPayment(ctx, req.Token, in)
	if err != nil {
		return nil, flowError(err)
	}
	return api.ClaimPayment200JSONResponse(orderView(v)), nil
}

// UndoClaimPayment takes a claim back within the undo window (PAY-17).
func (s *server) UndoClaimPayment(ctx context.Context, req api.UndoClaimPaymentRequestObject) (api.UndoClaimPaymentResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	v, err := s.deps.Flow.UndoClaim(ctx, req.Token)
	if err != nil {
		return nil, flowError(err)
	}
	return api.UndoClaimPayment200JSONResponse(orderView(v)), nil
}

// ValidateVoucher previews a discount through the same code path as order creation (DSC-07).
func (s *server) ValidateVoucher(ctx context.Context, req api.ValidateVoucherRequestObject) (api.ValidateVoucherResponseObject, error) {
	if s.deps.Checkout == nil {
		return nil, errNotImplemented
	}
	b := req.Body
	if b == nil {
		return nil, validation("body is required")
	}
	in := checkout.PreviewInput{Code: b.Code}
	for _, it := range b.Items {
		in.Items = append(in.Items, checkout.Item{VariantID: it.VariantId, Qty: it.Qty})
	}
	if b.ShippingCostIdr != nil {
		in.ShippingCostIDR = *b.ShippingCostIdr
	}
	if b.Email != nil {
		in.Email = *b.Email
	}
	if b.Phone != nil {
		in.Phone = *b.Phone
	}
	res, err := s.deps.Checkout.PreviewVoucher(ctx, in)
	var fail *checkout.Failure
	if errors.As(err, &fail) && errors.Is(fail, checkout.ErrValidation) {
		return nil, validation("%s", fail.Message)
	}
	if err != nil {
		return nil, fmt.Errorf("httpserver: preview voucher: %w", err)
	}
	out := api.ValidateVoucher200JSONResponse{Valid: res.Valid, DiscountIdr: res.DiscountIDR}
	if res.Reason != "" {
		r := api.VoucherInvalidReason(res.Reason)
		out.Reason = &r
	}
	return out, nil
}
