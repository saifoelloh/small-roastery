package httpserver

import (
	"context"
	"errors"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"smallroastery/internal/api"
	"smallroastery/internal/auth"
	"smallroastery/internal/inventory"
)

// inventoryErr maps inventory errors to API errors.
func inventoryErr(err error) error {
	switch {
	case errors.Is(err, inventory.ErrInvalid):
		return &apiError{http.StatusBadRequest, "validation", err.Error()}
	case errors.Is(err, inventory.ErrNotFound):
		return &apiError{http.StatusNotFound, "not_found", "not found"}
	case errors.Is(err, inventory.ErrLotExceeded):
		return &apiError{http.StatusConflict, "lot_exceeded", err.Error()}
	case errors.Is(err, inventory.ErrConflict):
		return &apiError{http.StatusConflict, "conflict", err.Error()}
	}
	return err
}

func actorOf(ctx context.Context) string {
	if sess, ok := ctx.Value(ctxSession).(auth.Session); ok {
		return sess.Email
	}
	return "unknown"
}

// pageParam keeps an explicit 0 from silently falling back to the default, so validation can reject it.
func pageParam(p *int) int {
	if p == nil {
		return 0
	}
	if *p == 0 {
		return -1
	}
	return *p
}

func lotToAPI(l inventory.Lot) api.GreenLot {
	out := api.GreenLot{
		Id: l.ID, Supplier: l.Supplier, WeightG: l.WeightG, PricePerKgIdr: l.PricePerKgIDR,
		ReceivedAt: openapi_types.Date{Time: l.ReceivedAt}, CommittedG: l.CommittedG, RemainingG: l.RemainingG, CreatedAt: l.CreatedAt,
	}
	if l.Note != "" {
		out.Note = &l.Note
	}
	return out
}

func lotInput(b api.GreenLotInput) inventory.LotInput {
	return inventory.LotInput{Supplier: b.Supplier, WeightG: b.WeightG, PricePerKgIDR: b.PricePerKgIdr, ReceivedAt: b.ReceivedAt.Time, Note: orDefault(b.Note, "")}
}

func f32(p *float64) *float32 {
	if p == nil {
		return nil
	}
	v := float32(*p)
	return &v
}

func batchToAPI(b inventory.Batch) api.Batch {
	out := api.Batch{
		Id: b.ID, GreenLotId: b.LotID, ProductId: b.ProductID, ProductName: b.ProductName, Status: api.BatchStatus(b.Status),
		GreenG: b.GreenG, ExpectedRoastedG: b.ExpectedRoastedG, RoastedG: b.RoastedG, ShrinkPctActual: f32(b.ShrinkPctActual),
		Profile: b.Profile, PlannedFor: openapi_types.Date{Time: b.PlannedFor}, CreatedAt: b.CreatedAt,
		CostIdr: b.CostIDR, CostPerKgRoastedIdr: b.CostPerKgRoastedIDR,
	}
	if b.RoastDate != nil {
		out.RoastDate = &openapi_types.Date{Time: *b.RoastDate}
	}
	return out
}

func (s *server) AdminListGreenLots(ctx context.Context, req api.AdminListGreenLotsRequestObject) (api.AdminListGreenLotsResponseObject, error) {
	p := req.Params
	res, err := s.deps.Inventory.ListLots(ctx, orDefault(p.Q, ""), pageParam(p.Page), pageParam(p.PageSize))
	if err != nil {
		return nil, inventoryErr(err)
	}
	items := make([]api.GreenLot, len(res.Items))
	for i, l := range res.Items {
		items[i] = lotToAPI(l)
	}
	return api.AdminListGreenLots200JSONResponse{Items: items, Total: res.Total, Page: res.Page, PageSize: res.PageSize}, nil
}

func (s *server) AdminCreateGreenLot(ctx context.Context, req api.AdminCreateGreenLotRequestObject) (api.AdminCreateGreenLotResponseObject, error) {
	l, err := s.deps.Inventory.CreateLot(ctx, actorOf(ctx), lotInput(*req.Body))
	if err != nil {
		return nil, inventoryErr(err)
	}
	return api.AdminCreateGreenLot201JSONResponse(lotToAPI(l)), nil
}

func (s *server) AdminGetGreenLot(ctx context.Context, req api.AdminGetGreenLotRequestObject) (api.AdminGetGreenLotResponseObject, error) {
	l, err := s.deps.Inventory.GetLot(ctx, req.Id)
	if err != nil {
		return nil, inventoryErr(err)
	}
	return api.AdminGetGreenLot200JSONResponse(lotToAPI(l)), nil
}

func (s *server) AdminUpdateGreenLot(ctx context.Context, req api.AdminUpdateGreenLotRequestObject) (api.AdminUpdateGreenLotResponseObject, error) {
	l, err := s.deps.Inventory.UpdateLot(ctx, actorOf(ctx), req.Id, lotInput(*req.Body))
	if err != nil {
		return nil, inventoryErr(err)
	}
	return api.AdminUpdateGreenLot200JSONResponse(lotToAPI(l)), nil
}

func (s *server) AdminDeleteGreenLot(ctx context.Context, req api.AdminDeleteGreenLotRequestObject) (api.AdminDeleteGreenLotResponseObject, error) {
	if err := s.deps.Inventory.DeleteLot(ctx, actorOf(ctx), req.Id); err != nil {
		return nil, inventoryErr(err)
	}
	return api.AdminDeleteGreenLot204Response{}, nil
}

func (s *server) AdminListBatches(ctx context.Context, req api.AdminListBatchesRequestObject) (api.AdminListBatchesResponseObject, error) {
	p := req.Params
	f := inventory.BatchFilter{LotID: p.GreenLotId, ProductID: p.ProductId, Page: pageParam(p.Page), PageSize: pageParam(p.PageSize)}
	if p.Status != nil {
		f.Status = string(*p.Status)
	}
	res, err := s.deps.Inventory.ListBatches(ctx, f)
	if err != nil {
		return nil, inventoryErr(err)
	}
	items := make([]api.Batch, len(res.Items))
	for i, b := range res.Items {
		items[i] = batchToAPI(b)
	}
	return api.AdminListBatches200JSONResponse{Items: items, Total: res.Total, Page: res.Page, PageSize: res.PageSize}, nil
}

func (s *server) AdminPlanBatch(ctx context.Context, req api.AdminPlanBatchRequestObject) (api.AdminPlanBatchResponseObject, error) {
	b := req.Body
	out, err := s.deps.Inventory.PlanBatch(ctx, actorOf(ctx), inventory.BatchPlan{
		LotID: b.GreenLotId, ProductID: b.ProductId, GreenG: b.GreenG, Profile: orDefault(b.Profile, ""), PlannedFor: b.PlannedFor.Time,
	})
	if err != nil {
		return nil, inventoryErr(err)
	}
	return api.AdminPlanBatch201JSONResponse(batchToAPI(out)), nil
}

func (s *server) AdminCompleteBatch(ctx context.Context, req api.AdminCompleteBatchRequestObject) (api.AdminCompleteBatchResponseObject, error) {
	out, err := s.deps.Inventory.CompleteBatch(ctx, actorOf(ctx), req.Id, req.Body.RoastedG, req.Body.RoastDate.Time)
	if err != nil {
		return nil, inventoryErr(err)
	}
	return api.AdminCompleteBatch200JSONResponse(batchToAPI(out)), nil
}

func (s *server) AdminCancelBatch(ctx context.Context, req api.AdminCancelBatchRequestObject) (api.AdminCancelBatchResponseObject, error) {
	out, err := s.deps.Inventory.CancelBatch(ctx, actorOf(ctx), req.Id)
	if err != nil {
		return nil, inventoryErr(err)
	}
	return api.AdminCancelBatch200JSONResponse(batchToAPI(out)), nil
}

func (s *server) AdminAdjustStock(ctx context.Context, req api.AdminAdjustStockRequestObject) (api.AdminAdjustStockResponseObject, error) {
	st, err := s.deps.Inventory.Adjust(ctx, actorOf(ctx), req.Body.BatchId, req.Body.Grams, req.Body.Reason)
	if err != nil {
		return nil, inventoryErr(err)
	}
	return api.AdminAdjustStock200JSONResponse{BatchId: st.BatchID, OnHandG: st.OnHandG, ReservedG: st.ReservedG, AvailableG: st.AvailableG}, nil
}

func (s *server) AdminInventoryReport(ctx context.Context, req api.AdminInventoryReportRequestObject) (api.AdminInventoryReportResponseObject, error) {
	r, err := s.deps.Inventory.Report(ctx, orDefault(req.Params.IncludeEmpty, false))
	if err != nil {
		return nil, inventoryErr(err)
	}
	out := api.InventoryReport{Lots: make([]api.InventoryLotLine, len(r.Lots)), Batches: make([]api.InventoryBatchLine, len(r.Batches))}
	for i, l := range r.Lots {
		out.Lots[i] = api.InventoryLotLine{LotId: l.LotID, Supplier: l.Supplier, ReceivedAt: openapi_types.Date{Time: l.ReceivedAt}, WeightG: l.WeightG, CommittedG: l.CommittedG, RemainingG: l.RemainingG}
	}
	for i, b := range r.Batches {
		out.Batches[i] = api.InventoryBatchLine{
			BatchId: b.BatchID, ProductId: b.ProductID, ProductName: b.ProductName, RoastDate: openapi_types.Date{Time: b.RoastDate},
			GreenG: b.GreenG, RoastedG: b.RoastedG, OnHandG: b.OnHandG, ReservedG: b.ReservedG, AvailableG: b.AvailableG, ShrinkPctActual: f32(b.ShrinkPctActual),
			CostIdr: b.CostIDR, CostPerKgRoastedIdr: b.CostPerKgRoastedIDR,
		}
	}
	return api.AdminInventoryReport200JSONResponse(out), nil
}
