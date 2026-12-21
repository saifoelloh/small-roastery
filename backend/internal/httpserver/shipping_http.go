package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"smallroastery/internal/api"
	"smallroastery/internal/catalog"
	"smallroastery/internal/pricing"
	"smallroastery/internal/shipping"
)

const (
	maxCartQty   = 20
	maxCartLines = 20
	maxAreaItems = 20
)

func validation(format string, args ...any) error {
	return &apiError{http.StatusBadRequest, "validation", fmt.Sprintf(format, args...)}
}

func (s *server) clientKey(ctx context.Context) string {
	r, _ := ctx.Value(ctxRequest).(*http.Request)
	if r == nil {
		return ""
	}
	return clientIP(r, s.deps.TrustProxy)
}

func (s *server) SearchShippingAreas(ctx context.Context, req api.SearchShippingAreasRequestObject) (api.SearchShippingAreasResponseObject, error) {
	if s.deps.ShippingProvider == nil {
		return nil, errNotImplemented
	}
	if !s.areaLimit.Allow(s.clientKey(ctx)) {
		return nil, &apiError{http.StatusTooManyRequests, "rate_limited", "too many searches, try again in a minute"}
	}
	q := strings.TrimSpace(req.Params.Q)
	if n := utf8.RuneCountInString(q); n < 3 || n > 100 {
		return nil, validation("q must be between 3 and 100 characters")
	}
	svc, err := shipping.NewService(shipping.Config{Provider: s.deps.ShippingProvider})
	if err != nil {
		return nil, err
	}
	areas, err := svc.SearchAreas(ctx, q)
	if errors.Is(err, shipping.ErrProviderUnavailable) {
		return nil, &apiError{http.StatusServiceUnavailable, "shipping_unavailable", "area search is unavailable, try again shortly"}
	}
	if err != nil {
		return nil, err
	}
	items := make([]api.ShippingArea, 0, min(len(areas), maxAreaItems))
	for _, a := range areas[:min(len(areas), maxAreaItems)] {
		var postal *string
		if a.PostalCode != "" {
			postal = &a.PostalCode
		}
		items = append(items, api.ShippingArea{Id: a.ID, Name: a.Name, City: a.City, Province: a.Province, PostalCode: postal})
	}
	return api.SearchShippingAreas200JSONResponse{Items: items}, nil
}

// cartWeight sums grams x qty over the cart (same variant on several lines is merged) and adds the tare.
func (s *server) cartWeight(ctx context.Context, items []api.CartItem, tare int) (int, error) {
	if len(items) < 1 || len(items) > maxCartLines {
		return 0, validation("items must have between 1 and %d lines", maxCartLines)
	}
	qty := map[string]int{}
	var order []api.CartItem
	for _, it := range items {
		if it.Qty < 1 || it.Qty > maxCartQty {
			return 0, validation("qty must be between 1 and %d", maxCartQty)
		}
		k := it.VariantId.String()
		if _, seen := qty[k]; !seen {
			order = append(order, it)
		}
		qty[k] += it.Qty
		if qty[k] > maxCartQty {
			return 0, validation("qty per variant must be at most %d", maxCartQty)
		}
	}
	grams := make([]int64, 0, len(order))
	for _, it := range order {
		v, err := s.deps.Catalog.SellableVariant(ctx, it.VariantId)
		if errors.Is(err, catalog.ErrNotFound) {
			return 0, validation("variant %s is not available", it.VariantId)
		}
		if err != nil {
			return 0, err
		}
		grams = append(grams, int64(v.WeightG)*int64(qty[it.VariantId.String()]))
	}
	total, err := pricing.TotalWeight(grams, int64(tare))
	if err != nil {
		return 0, fmt.Errorf("cart weight: %w", err)
	}
	return int(total), nil
}

func (s *server) GetShippingRates(ctx context.Context, req api.GetShippingRatesRequestObject) (api.GetShippingRatesResponseObject, error) {
	if s.deps.ShippingProvider == nil || s.deps.Settings == nil || s.deps.Catalog == nil {
		return nil, errNotImplemented
	}
	if !s.rateLimit.Allow(s.clientKey(ctx)) {
		return nil, &apiError{http.StatusTooManyRequests, "rate_limited", "too many requests, try again in a minute"}
	}
	b := req.Body
	if b == nil {
		return nil, validation("body is required")
	}
	dest := strings.TrimSpace(b.DestinationAreaId)
	if n := utf8.RuneCountInString(dest); n < 1 || n > 100 {
		return nil, validation("destination_area_id must be between 1 and 100 characters")
	}
	var coord *shipping.Coord
	switch {
	case (b.DestLat == nil) != (b.DestLng == nil):
		return nil, validation("dest_lat and dest_lng must be given together")
	case b.DestLat != nil:
		lat, lng := float64(*b.DestLat), float64(*b.DestLng)
		if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
			return nil, validation("dest_lat or dest_lng is out of range")
		}
		coord = &shipping.Coord{Lat: lat, Lng: lng}
	}

	snap, err := s.deps.Settings.Get(ctx)
	if err != nil {
		return nil, err
	}
	weight, err := s.cartWeight(ctx, b.Items, snap.PackagingTareG)
	if err != nil {
		return nil, err
	}
	promise, err := snap.Promise()
	if err != nil {
		return nil, fmt.Errorf("stored shipping promise: %w", err)
	}

	flat := snap.FlatRateFallback
	var fallback shipping.Provider
	if flat.Enabled && flat.CostIDR > 0 {
		fallback = shipping.NewFlatRateProvider(flat.CostIDR)
	}
	var res shipping.Result
	if snap.Origin.AreaID == "" {
		res = flatOnly(ctx, fallback)
	} else {
		svc, err := shipping.NewService(shipping.Config{
			Provider: s.deps.ShippingProvider, Fallback: fallback, Cache: s.deps.RateCache,
			CacheTTL: time.Duration(snap.RateCacheTTLH) * time.Hour, InstantRounding: snap.InstantRounding,
		})
		if err != nil {
			return nil, err
		}
		in := shipping.RateInput{OriginAreaID: snap.Origin.AreaID, DestAreaID: dest, WeightG: weight, DestCoord: coord,
			Dims: &shipping.Dims{LengthCM: snap.BoxDims.LengthCM, WidthCM: snap.BoxDims.WidthCM, HeightCM: snap.BoxDims.HeightCM}}
		if res, err = svc.Rates(ctx, in); err != nil {
			return nil, fmt.Errorf("shipping rates: %w", err)
		}
	}

	now := s.clk.Now()
	rates := make([]api.ShippingRate, 0, len(res.Rates))
	for _, r := range res.Rates {
		service := r.Service
		if r.IsFallback {
			service = flat.Label
		}
		rates = append(rates, api.ShippingRate{
			Courier: r.Courier, Service: service, Class: api.CourierClass(r.Class), CostIdr: r.CostIDR, EtdText: r.ETDText, IsFallback: r.IsFallback,
			EstShipDate: openapi_types.Date{Time: shipping.EstShipDate(now, r.Class, promise)},
		})
	}
	return api.GetShippingRates200JSONResponse{Rates: rates, NeedManualConfirmation: res.NeedManualConfirmation || len(rates) == 0, TotalWeightG: weight}, nil
}

// flatOnly is the result when no origin is configured, so the provider cannot be asked.
func flatOnly(ctx context.Context, fallback shipping.Provider) shipping.Result {
	if fallback != nil {
		if rs, err := fallback.GetRates(ctx, shipping.RateInput{}); err == nil && len(rs) > 0 {
			for i := range rs {
				rs[i].IsFallback = true
			}
			return shipping.Result{Rates: rs}
		}
	}
	return shipping.Result{NeedManualConfirmation: true}
}
