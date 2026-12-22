package httpserver

import (
	"context"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"smallroastery/internal/api"
)

// AdminDashboard maps the orderflow overview to the contract (ADM-03, SHP-12).
func (s *server) AdminDashboard(ctx context.Context, _ api.AdminDashboardRequestObject) (api.AdminDashboardResponseObject, error) {
	if s.deps.Flow == nil {
		return nil, errNotImplemented
	}
	d, err := s.deps.Flow.Dashboard(ctx)
	if err != nil {
		return nil, flowError(err)
	}
	out := api.Dashboard{
		AwaitingPaymentCount: d.AwaitingPayment, PaymentReviewCount: d.PaymentReview, ToProcessCount: d.ToProcess,
		LateShippingCount: d.LateCount, LateShipping: make([]api.DashboardOrderRef, len(d.Late)), ProductsWithoutPhoto: d.ProductsWithoutPhoto,
	}
	for i, l := range d.Late {
		out.LateShipping[i] = api.DashboardOrderRef{
			Id: l.ID, OrderNumber: l.OrderNumber, Status: api.OrderStatus(l.Status), PaidAt: l.PaidAt,
			PromisedShipDate: openapi_types.Date{Time: l.PromisedShipDate},
		}
	}
	for _, p := range d.Stock {
		out.RoastedStock = append(out.RoastedStock, struct {
			AvailableG  int                `json:"available_g"`
			OnHandG     int                `json:"on_hand_g"`
			ProductId   openapi_types.UUID `json:"product_id"`
			ProductName string             `json:"product_name"`
			ReservedG   int                `json:"reserved_g"`
		}{AvailableG: p.AvailableG, OnHandG: p.OnHandG, ProductId: p.ProductID, ProductName: p.Name, ReservedG: p.ReservedG})
	}
	out.RoastedStock = nonNil(out.RoastedStock)
	out.TodayQuota.Date = openapi_types.Date{Time: d.Quota.Date}
	out.TodayQuota.Used = d.Quota.Used
	out.TodayQuota.Cap = d.Quota.Cap
	return api.AdminDashboard200JSONResponse(out), nil
}

// nonNil keeps an empty list as [] instead of null in JSON.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
