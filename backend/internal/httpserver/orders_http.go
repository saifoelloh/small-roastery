package httpserver

import (
	"context"
	"errors"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"smallroastery/internal/api"
	"smallroastery/internal/checkout"
	"smallroastery/internal/shipping"
)

// CreateOrder answers 201 for a new order and 200 for a replay of the same Idempotency-Key (CHK-05).
func (s *server) CreateOrder(ctx context.Context, req api.CreateOrderRequestObject) (api.CreateOrderResponseObject, error) {
	if s.deps.Checkout == nil {
		return nil, errNotImplemented
	}
	b := req.Body
	if b == nil {
		return nil, validation("body is required")
	}
	in := checkout.Input{
		IdempotencyKey: req.Params.IdempotencyKey,
		ClientIP:       s.clientKey(ctx),
		CaptchaToken:   b.CaptchaToken,
		CustomerName:   b.Customer.Name, Phone: b.Customer.Phone, Email: b.Customer.Email,
		Address: b.Address.Text, PostalCode: b.Address.PostalCode, DestinationAreaID: b.Address.DestinationAreaId,
		DestLat: floatPtr(b.Address.DestLat), DestLng: floatPtr(b.Address.DestLng),
		Courier: b.Shipping.Courier, Service: b.Shipping.Service, Class: shipping.Class(b.Shipping.Class),
	}
	for _, it := range b.Items {
		in.Items = append(in.Items, checkout.Item{VariantID: it.VariantId, Qty: it.Qty})
	}
	if b.VoucherCode != nil {
		in.VoucherCode = *b.VoucherCode
	}
	if b.Note != nil {
		in.Note = *b.Note
	}
	if b.Expected != nil {
		in.Expected = &checkout.Totals{SubtotalIDR: b.Expected.SubtotalIdr, DiscountIDR: b.Expected.DiscountIdr, ShippingIDR: b.Expected.ShippingIdr}
	}

	res, err := s.deps.Checkout.Create(ctx, in)
	var failure *checkout.Failure
	if errors.As(err, &failure) {
		if resp, ok := orderFailure(failure); ok {
			return resp, nil
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	banks := make([]api.BankAccount, len(res.BankAccounts))
	for i, a := range res.BankAccounts {
		banks[i] = api.BankAccount{Bank: a.Bank, AccountNumber: a.AccountNumber, AccountName: a.AccountName}
	}
	out := api.CreatedOrder{
		TrackingToken: res.TrackingToken, OrderNumber: res.OrderNumber, Status: api.OrderStatus(res.Status),
		SubtotalIdr: res.SubtotalIDR, DiscountIdr: res.DiscountIDR, ShippingCostIdr: res.ShippingCostIDR,
		UniqueCode: res.UniqueCode, TransferAmountIdr: res.TransferAmountIDR, BankAccounts: banks,
		ExpiresAt: res.ExpiresAt, EstShipDate: openapi_types.Date{Time: res.EstShipDate},
	}
	if res.Replayed {
		return api.CreateOrder200JSONResponse(out), nil
	}
	return api.CreateOrder201JSONResponse(out), nil
}

func floatPtr(v *float32) *float64 {
	if v == nil {
		return nil
	}
	f := float64(*v)
	return &f
}

// orderFailure maps a rejected order to the status and code the contract lists for POST /api/orders.
func orderFailure(f *checkout.Failure) (api.CreateOrderResponseObject, bool) {
	e := api.OrderError{Code: f.Kind.Error(), Message: f.Message}
	if len(f.Shortages) > 0 {
		sh := make([]api.StockShortage, len(f.Shortages))
		for i, s := range f.Shortages {
			sh[i] = api.StockShortage{
				ProductId: s.ProductID, VariantId: s.VariantID, ProductName: s.ProductName, WeightG: s.WeightG,
				RequestedQty: s.RequestedQty, AvailableQty: s.AvailableQty,
			}
		}
		e.Shortages = &sh
	}
	if f.VoucherReason != "" {
		r := api.VoucherInvalidReason(f.VoucherReason)
		e.VoucherReason = &r
	}
	if f.Totals != nil {
		e.Totals = &api.OrderTotals{SubtotalIdr: f.Totals.SubtotalIDR, DiscountIdr: f.Totals.DiscountIDR, ShippingIdr: f.Totals.ShippingIDR}
	}
	switch {
	case errors.Is(f, checkout.ErrValidation):
		return api.CreateOrder400JSONResponse{OrderErrorJSONResponse: api.OrderErrorJSONResponse(e)}, true
	case errors.Is(f, checkout.ErrCaptchaFailed):
		return api.CreateOrder403JSONResponse(e), true
	case errors.Is(f, checkout.ErrVoucherInvalid), errors.Is(f, checkout.ErrShippingUnavailable):
		return api.CreateOrder422JSONResponse(e), true
	case errors.Is(f, checkout.ErrUniqueCodeExhausted):
		return api.CreateOrder503JSONResponse(e), true
	case errors.Is(f, checkout.ErrStoreClosed), errors.Is(f, checkout.ErrDailyCapFull), errors.Is(f, checkout.ErrOutOfStock), errors.Is(f, checkout.ErrIdempotencyConflict), errors.Is(f, checkout.ErrTotalChanged):
		return api.CreateOrder409JSONResponse(e), true
	}
	return nil, false
}
