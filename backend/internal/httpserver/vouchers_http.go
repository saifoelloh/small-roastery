package httpserver

import (
	"context"
	"errors"
	"net/http"

	"smallroastery/internal/api"
	"smallroastery/internal/discount"
	"smallroastery/internal/pricing"
)

func voucherErr(err error) error {
	switch {
	case errors.Is(err, discount.ErrInvalid):
		return &apiError{http.StatusBadRequest, "validation", err.Error()}
	case errors.Is(err, discount.ErrNotFound):
		return &apiError{http.StatusNotFound, "not_found", "voucher not found"}
	case errors.Is(err, discount.ErrConflict):
		return &apiError{http.StatusConflict, "conflict", err.Error()}
	}
	return err
}

func voucherToAPI(v discount.Voucher) api.Voucher {
	return api.Voucher{
		Id: v.ID, Code: v.Code, Type: api.VoucherType(v.Kind), Percent: v.Percent, AmountIdr: v.AmountIDR,
		MaxDiscountIdr: v.MaxDiscountIDR, MinSpendIdr: v.MinSpendIDR, StartsAt: v.StartsAt, EndsAt: v.EndsAt,
		MaxTotalUses: v.MaxTotalUses, MaxPerBuyer: v.MaxPerBuyer, IsActive: v.IsActive, UsedCount: v.UsedCount, CreatedAt: v.CreatedAt,
	}
}

func voucherFields(b api.VoucherInput) discount.Fields {
	return discount.Fields{
		Code: b.Code, Kind: pricing.DiscountKind(b.Type), Percent: b.Percent, AmountIDR: b.AmountIdr, MaxDiscountIDR: b.MaxDiscountIdr,
		MinSpendIDR: b.MinSpendIdr, StartsAt: b.StartsAt, EndsAt: b.EndsAt, MaxTotalUses: b.MaxTotalUses, MaxPerBuyer: b.MaxPerBuyer, IsActive: b.IsActive,
	}
}

func (s *server) AdminListVouchers(ctx context.Context, req api.AdminListVouchersRequestObject) (api.AdminListVouchersResponseObject, error) {
	if s.deps.Discount == nil {
		return nil, errNotImplemented
	}
	p := req.Params
	res, err := s.deps.Discount.List(ctx, discount.ListQuery{
		Q: orDefault(p.Q, ""), IsActive: p.IsActive, Page: pageParam(p.Page), PageSize: pageParam(p.PageSize),
	})
	if err != nil {
		return nil, voucherErr(err)
	}
	out := api.AdminListVouchers200JSONResponse{Items: make([]api.Voucher, len(res.Items)), Total: res.Total, Page: res.Page, PageSize: res.PageSize}
	for i, v := range res.Items {
		out.Items[i] = voucherToAPI(v)
	}
	return out, nil
}

func (s *server) AdminCreateVoucher(ctx context.Context, req api.AdminCreateVoucherRequestObject) (api.AdminCreateVoucherResponseObject, error) {
	if s.deps.Discount == nil {
		return nil, errNotImplemented
	}
	v, err := s.deps.Discount.Create(ctx, actorOf(ctx), voucherFields(*req.Body))
	if err != nil {
		return nil, voucherErr(err)
	}
	return api.AdminCreateVoucher201JSONResponse(voucherToAPI(v)), nil
}

func (s *server) AdminGetVoucher(ctx context.Context, req api.AdminGetVoucherRequestObject) (api.AdminGetVoucherResponseObject, error) {
	if s.deps.Discount == nil {
		return nil, errNotImplemented
	}
	v, err := s.deps.Discount.Get(ctx, req.Id)
	if err != nil {
		return nil, voucherErr(err)
	}
	return api.AdminGetVoucher200JSONResponse(voucherToAPI(v)), nil
}

func (s *server) AdminUpdateVoucher(ctx context.Context, req api.AdminUpdateVoucherRequestObject) (api.AdminUpdateVoucherResponseObject, error) {
	if s.deps.Discount == nil {
		return nil, errNotImplemented
	}
	v, err := s.deps.Discount.Update(ctx, actorOf(ctx), req.Id, voucherFields(*req.Body))
	if err != nil {
		return nil, voucherErr(err)
	}
	return api.AdminUpdateVoucher200JSONResponse(voucherToAPI(v)), nil
}

func (s *server) AdminDeleteVoucher(ctx context.Context, req api.AdminDeleteVoucherRequestObject) (api.AdminDeleteVoucherResponseObject, error) {
	if s.deps.Discount == nil {
		return nil, errNotImplemented
	}
	if err := s.deps.Discount.Delete(ctx, actorOf(ctx), req.Id); err != nil {
		return nil, voucherErr(err)
	}
	return api.AdminDeleteVoucher204Response{}, nil
}
