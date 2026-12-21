package httpserver

import (
	"context"

	"smallroastery/internal/api"
)

// Placeholders until the owning task implements them; delete this file then.

func (*server) AdminListOrders(context.Context, api.AdminListOrdersRequestObject) (api.AdminListOrdersResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminGetOrder(context.Context, api.AdminGetOrderRequestObject) (api.AdminGetOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminApproveOrder(context.Context, api.AdminApproveOrderRequestObject) (api.AdminApproveOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminReturnOrderToPending(context.Context, api.AdminReturnOrderToPendingRequestObject) (api.AdminReturnOrderToPendingResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminRecoverOrder(context.Context, api.AdminRecoverOrderRequestObject) (api.AdminRecoverOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminProcessOrder(context.Context, api.AdminProcessOrderRequestObject) (api.AdminProcessOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminMarkRefundRequired(context.Context, api.AdminMarkRefundRequiredRequestObject) (api.AdminMarkRefundRequiredResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminMarkRefunded(context.Context, api.AdminMarkRefundedRequestObject) (api.AdminMarkRefundedResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminCompleteOrder(context.Context, api.AdminCompleteOrderRequestObject) (api.AdminCompleteOrderResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminUpdateShipment(context.Context, api.AdminUpdateShipmentRequestObject) (api.AdminUpdateShipmentResponseObject, error) {
	return nil, errNotImplemented
}

func (*server) AdminUpdateOrderAddress(context.Context, api.AdminUpdateOrderAddressRequestObject) (api.AdminUpdateOrderAddressResponseObject, error) {
	return nil, errNotImplemented
}
