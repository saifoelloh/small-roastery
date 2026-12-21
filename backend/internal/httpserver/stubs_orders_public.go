package httpserver

import (
	"context"

	"smallroastery/internal/api"
)

// Placeholders until the owning task implements them; delete this file then.

func (*server) CreateOrder(context.Context, api.CreateOrderRequestObject) (api.CreateOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) TrackOrder(context.Context, api.TrackOrderRequestObject) (api.TrackOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) LookupOrder(context.Context, api.LookupOrderRequestObject) (api.LookupOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) ClaimPayment(context.Context, api.ClaimPaymentRequestObject) (api.ClaimPaymentResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) UndoClaimPayment(context.Context, api.UndoClaimPaymentRequestObject) (api.UndoClaimPaymentResponseObject, error) {
	return nil, errNotImplemented
}
