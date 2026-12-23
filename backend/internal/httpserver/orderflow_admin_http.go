package httpserver

import (
	"context"
	"slices"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"smallroastery/internal/api"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orders"
)

func optNote(b *api.OptionalNote) string {
	if b == nil || b.Note == nil {
		return ""
	}
	return *b.Note
}

func reqNote(b *api.Note) string {
	if b == nil {
		return ""
	}
	return b.Note
}

// AdminListOrders is the order queue (PAY-07, ADM-09).
func (s *server) AdminListOrders(ctx context.Context, req api.AdminListOrdersRequestObject) (api.AdminListOrdersResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	p := req.Params
	q := orderflow.ListQuery{Amount: p.Amount, Page: pageParam(p.Page), PageSize: pageParam(p.PageSize)}
	if p.Status != nil {
		st := orders.Status(*p.Status)
		q.Status = &st
	}
	if p.Q != nil {
		q.Q = *p.Q
	}
	res, err := s.deps.Flow.AdminList(ctx, q)
	if err != nil {
		return nil, flowError(err)
	}
	out := api.AdminListOrders200JSONResponse{Items: make([]api.AdminOrderSummary, len(res.Items)), Total: res.Total, Page: res.Page, PageSize: res.PageSize}
	for i, it := range res.Items {
		out.Items[i] = api.AdminOrderSummary{
			Id: it.ID, OrderNumber: it.OrderNumber, Status: api.OrderStatus(it.Status), CustomerName: it.CustomerName,
			TransferAmountIdr: it.TransferAmountIDR, ItemCount: it.ItemCount, CreatedAt: it.CreatedAt, ExpiresAt: it.ExpiresAt,
			PaymentClaimedAt: it.PaymentClaimedAt, AmountDuplicates: dupRefs(it.AmountDuplicates),
		}
	}
	return out, nil
}

func (s *server) AdminGetOrder(ctx context.Context, req api.AdminGetOrderRequestObject) (api.AdminGetOrderResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	a, err := s.deps.Flow.AdminGet(ctx, req.Id)
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminGetOrder200JSONResponse(adminOrder(a)), nil
}

func (s *server) AdminApproveOrder(ctx context.Context, req api.AdminApproveOrderRequestObject) (api.AdminApproveOrderResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	a, err := s.deps.Flow.Approve(ctx, actorOf(ctx), req.Id, optNote(req.Body))
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminApproveOrder200JSONResponse(adminOrder(a)), nil
}

func (s *server) AdminReturnOrderToPending(ctx context.Context, req api.AdminReturnOrderToPendingRequestObject) (api.AdminReturnOrderToPendingResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	a, err := s.deps.Flow.ReturnToPending(ctx, actorOf(ctx), req.Id, reqNote(req.Body))
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminReturnOrderToPending200JSONResponse(adminOrder(a)), nil
}

func (s *server) AdminRecoverOrder(ctx context.Context, req api.AdminRecoverOrderRequestObject) (api.AdminRecoverOrderResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	a, err := s.deps.Flow.Recover(ctx, actorOf(ctx), req.Id, optNote(req.Body))
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminRecoverOrder200JSONResponse(adminOrder(a)), nil
}

func (s *server) AdminProcessOrder(ctx context.Context, req api.AdminProcessOrderRequestObject) (api.AdminProcessOrderResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	a, err := s.deps.Flow.Process(ctx, actorOf(ctx), req.Id, optNote(req.Body))
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminProcessOrder200JSONResponse(adminOrder(a)), nil
}

func (s *server) AdminMarkRefundRequired(ctx context.Context, req api.AdminMarkRefundRequiredRequestObject) (api.AdminMarkRefundRequiredResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	a, err := s.deps.Flow.RefundRequired(ctx, actorOf(ctx), req.Id, optNote(req.Body))
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminMarkRefundRequired200JSONResponse(adminOrder(a)), nil
}

func (s *server) AdminMarkRefunded(ctx context.Context, req api.AdminMarkRefundedRequestObject) (api.AdminMarkRefundedResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	a, err := s.deps.Flow.Refunded(ctx, actorOf(ctx), req.Id, reqNote(req.Body))
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminMarkRefunded200JSONResponse(adminOrder(a)), nil
}

func (s *server) AdminCompleteOrder(ctx context.Context, req api.AdminCompleteOrderRequestObject) (api.AdminCompleteOrderResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	a, err := s.deps.Flow.Complete(ctx, actorOf(ctx), req.Id, optNote(req.Body))
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminCompleteOrder200JSONResponse(adminOrder(a)), nil
}

func (s *server) AdminUpdateShipment(ctx context.Context, req api.AdminUpdateShipmentRequestObject) (api.AdminUpdateShipmentResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	if req.Body == nil {
		return nil, validation("body is required")
	}
	a, err := s.deps.Flow.UpdateShipment(ctx, actorOf(ctx), req.Id, orderflow.ShipmentInput{Courier: req.Body.Courier, Service: req.Body.Service, TrackingNumber: req.Body.TrackingNumber})
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminUpdateShipment200JSONResponse(adminOrder(a)), nil
}

func (s *server) AdminUpdateOrderAddress(ctx context.Context, req api.AdminUpdateOrderAddressRequestObject) (api.AdminUpdateOrderAddressResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	if req.Body == nil {
		return nil, validation("body is required")
	}
	a, err := s.deps.Flow.UpdateAddress(ctx, actorOf(ctx), req.Id, req.Body.Text)
	if err != nil {
		return nil, flowError(err)
	}
	return api.AdminUpdateOrderAddress200JSONResponse(adminOrder(a)), nil
}

func dupRefs(in []orderflow.DuplicateRef) []api.DuplicateOrderRef {
	out := make([]api.DuplicateOrderRef, len(in))
	for i, d := range in {
		out[i] = api.DuplicateOrderRef{Id: d.ID, OrderNumber: d.OrderNumber, Status: api.OrderStatus(d.Status), CreatedAt: d.CreatedAt}
	}
	return out
}

func adminOrder(a orderflow.AdminOrder) api.AdminOrder {
	out := api.AdminOrder{
		Id: a.ID, OrderNumber: a.OrderNumber, Status: api.OrderStatus(a.Status),
		Customer: api.AdminOrderCustomer{Name: a.CustomerName, Phone: a.Phone, Email: a.Email},
		Address: api.AdminOrderAddress{
			Text: a.Address, PostalCode: a.PostalCode, DestinationAreaId: a.DestinationAreaID, DestLat: float32Ptr(a.DestLat), DestLng: float32Ptr(a.DestLng),
		},
		Note: a.Note, TotalWeightG: a.TotalWeightG, SubtotalIdr: a.SubtotalIDR, DiscountIdr: a.DiscountIDR, ShippingCostIdr: a.ShippingCostIDR,
		UniqueCode: a.UniqueCode, TransferAmountIdr: a.TransferAmountIDR, VoucherCode: a.VoucherCode,
		Shipping: api.ShippingSnapshotView{
			Courier: a.Shipping.Courier, Service: a.Shipping.Service, Class: api.CourierClass(a.Shipping.Class), CostIdr: a.Shipping.CostIDR, EtdText: a.Shipping.ETDText,
		},
		CreatedAt: a.CreatedAt, ExpiresAt: a.ExpiresAt, PaidAt: a.PaidAt, PaymentClaimedAt: a.PaymentClaimedAt, ClaimCount: a.ClaimCount,
		ClaimSenderName: a.ClaimSenderName, ClaimedTransferAt: a.ClaimedTransferAt, AmountDuplicates: dupRefs(a.AmountDuplicates),
		Items:          make([]api.AdminOrderItem, len(a.Items)),
		Timeline:       make([]api.AdminTimelineEntry, len(a.Timeline)),
		AllowedActions: make([]api.OrderAction, 0, len(a.AllowedActions)+len(a.EditActions)),
	}
	if a.EstShipDate != nil {
		out.EstShipDate = &openapi_types.Date{Time: *a.EstShipDate}
	}
	if a.Shipment != nil {
		out.Shipment = &api.ShipmentView{Courier: a.Shipment.Courier, Service: a.Shipment.Service, TrackingNumber: a.Shipment.TrackingNumber, ShippedAt: a.Shipment.ShippedAt}
	}
	for i, it := range a.Items {
		dates := make([]openapi_types.Date, len(it.RoastDates))
		for j, d := range it.RoastDates {
			dates[j] = openapi_types.Date{Time: d}
		}
		out.Items[i] = api.AdminOrderItem{Name: it.Name, WeightG: it.WeightG, UnitPriceIdr: it.UnitPriceIDR, Quantity: it.Quantity, LineTotalIdr: it.LineTotalIDR, RoastDates: dates}
	}
	for i, en := range a.Timeline {
		te := api.AdminTimelineEntry{ToStatus: api.OrderStatus(en.To), Actor: api.Actor(en.Actor), CreatedAt: en.CreatedAt}
		if en.From != nil {
			f := api.OrderStatus(*en.From)
			te.FromStatus = &f
		}
		if en.Note != "" {
			n := en.Note
			te.Note = &n
		}
		out.Timeline[i] = te
	}
	for _, act := range slices.Concat(a.AllowedActions, a.EditActions) {
		out.AllowedActions = append(out.AllowedActions, api.OrderAction(act))
	}
	return out
}

func float32Ptr(f *float64) *float32 {
	if f == nil {
		return nil
	}
	v := float32(*f)
	return &v
}
