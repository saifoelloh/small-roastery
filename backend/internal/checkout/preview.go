package checkout

import (
	"context"
	"fmt"

	"smallroastery/internal/dbgen"
	"smallroastery/internal/discount"
	"smallroastery/internal/pricing"
)

// PreviewInput is a cart and buyer identity to price a voucher against.
type PreviewInput struct {
	Code            string
	Items           []Item
	ShippingCostIDR int64
	Email, Phone    string
}

// PreviewResult is the discount the same cart would get at order creation.
type PreviewResult struct {
	Valid       bool
	Reason      discount.Reason
	DiscountIDR int64
}

// clampDiscount is the one place a discount is limited to the subtotal; createOrder and the preview both use it (DSC-07).
func clampDiscount(res discount.Result, subtotal int64) int64 {
	return min(res.DiscountIDR, subtotal)
}

// PreviewVoucher evaluates a voucher without consuming it (DSC-07).
func (s *Service) PreviewVoucher(ctx context.Context, in PreviewInput) (PreviewResult, error) {
	items, err := mergeItems(in.Items)
	if err != nil {
		return PreviewResult{}, err
	}
	lines, err := s.loadLines(ctx, dbgen.New(s.d.Pool), items)
	if err != nil {
		return PreviewResult{}, err
	}
	lp := make([]pricing.Line, len(lines))
	for i, l := range lines {
		lp[i] = pricing.Line{UnitPriceIDR: l.row.PriceIdr, Qty: l.item.Qty}
	}
	subtotal, err := pricing.Subtotal(lp)
	if err != nil {
		return PreviewResult{}, fmt.Errorf("checkout: subtotal: %w", err)
	}
	res, err := s.d.Discount.Validate(ctx, discount.Input{
		Code: in.Code, Subtotal: subtotal, ShippingCost: in.ShippingCostIDR, Email: in.Email, Phone: in.Phone, Now: s.d.Clock.Now(),
	})
	if err != nil {
		return PreviewResult{}, fmt.Errorf("checkout: validate voucher: %w", err)
	}
	if !res.Valid {
		return PreviewResult{Reason: res.Reason}, nil
	}
	return PreviewResult{Valid: true, DiscountIDR: clampDiscount(res, subtotal)}, nil
}
