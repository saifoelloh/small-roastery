package checkout

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"smallroastery/internal/dbgen"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
)

// pickRate asks the provider (outside any transaction) and returns the rate the buyer chose (SHP-04, SHP-06).
// The buyer names courier, service and class; the cost always comes from the provider answer.
func (s *Service) pickRate(ctx context.Context, snap settings.Snapshot, n normalized, weight int) (shipping.Rate, error) {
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
			Provider: s.d.Provider, Fallback: fallback, Cache: s.d.RateCache,
			CacheTTL: time.Duration(snap.RateCacheTTLH) * time.Hour, InstantRounding: snap.InstantRounding,
		})
		if err != nil {
			return shipping.Rate{}, fmt.Errorf("checkout: shipping service: %w", err)
		}
		in := shipping.RateInput{
			OriginAreaID: snap.Origin.AreaID, DestAreaID: n.in.DestinationAreaID, WeightG: weight,
			Dims: &shipping.Dims{LengthCM: snap.BoxDims.LengthCM, WidthCM: snap.BoxDims.WidthCM, HeightCM: snap.BoxDims.HeightCM},
		}
		if n.in.Class == shipping.ClassInstant {
			in.DestCoord = &shipping.Coord{Lat: *n.in.DestLat, Lng: *n.in.DestLng}
		}
		if res, err = svc.Rates(ctx, in); err != nil {
			return shipping.Rate{}, fmt.Errorf("checkout: shipping rates: %w", err)
		}
	}
	for _, r := range res.Rates {
		service := r.Service
		if r.IsFallback {
			service = flat.Label // the label the storefront shows for the flat rate
		}
		if r.Courier == n.in.Courier && service == n.in.Service && r.Class == n.in.Class && r.CostIDR >= 0 {
			r.Service = service
			return r, nil
		}
	}
	return shipping.Rate{}, fail(ErrShippingUnavailable, "tarif pengiriman yang dipilih tidak tersedia, pilih ulang kurir")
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

// shippingSnapshot is stored with the order so later setting changes cannot alter it (SHP-04, SHP-07).
func shippingSnapshot(p plan) ([]byte, error) {
	type origin struct {
		AreaID     string `json:"area_id"`
		Address    string `json:"address"`
		PostalCode string `json:"postal_code,omitempty"`
	}
	b, err := json.Marshal(struct {
		Origin       origin `json:"origin"`
		Courier      string `json:"courier"`
		Service      string `json:"service"`
		Class        string `json:"class"`
		CostIDR      int64  `json:"cost_idr"`
		ETDText      string `json:"etd_text"`
		IsFallback   bool   `json:"is_fallback"`
		TotalWeightG int    `json:"total_weight_g"`
	}{
		origin{p.snap.Origin.AreaID, p.snap.Origin.Address, p.snap.Origin.PostalCode},
		p.rate.Courier, p.rate.Service, string(p.rate.Class), p.rate.CostIDR, p.rate.ETDText, p.rate.IsFallback, p.weight,
	})
	if err != nil {
		return nil, fmt.Errorf("checkout: encode shipping snapshot: %w", err)
	}
	return b, nil
}

// newToken returns a 256-bit tracking token as 43 base64url characters (ORD-06).
func newToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("checkout: tracking token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// businessDate is the Jakarta calendar date of t as a UTC-midnight time (the quota day, CAP-02).
func businessDate(t time.Time) time.Time {
	l := t.In(shipping.Jakarta())
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: businessDate(t), Valid: true} }

func numeric(f *float64) (pgtype.Numeric, error) {
	var n pgtype.Numeric
	if f == nil {
		return n, nil
	}
	if err := n.Scan(strconv.FormatFloat(*f, 'f', 6, 64)); err != nil {
		return n, fmt.Errorf("checkout: coordinate: %w", err)
	}
	return n, nil
}

func orderParams(p plan, id uuid.UUID, number, token string, snapshot []byte, subtotal, disc int64, code int, transfer int64, voucherID pgtype.UUID) (dbgen.CreateCheckoutOrderParams, error) {
	lat, err := numeric(p.n.in.DestLat)
	if err != nil {
		return dbgen.CreateCheckoutOrderParams{}, err
	}
	lng, err := numeric(p.n.in.DestLng)
	if err != nil {
		return dbgen.CreateCheckoutOrderParams{}, err
	}
	return dbgen.CreateCheckoutOrderParams{
		ID: id, OrderNumber: number, TrackingToken: token, CustomerName: p.n.in.CustomerName, Email: p.n.email,
		EmailNormalized: p.n.emailNorm, PhoneE164: p.n.phone, Address: p.n.in.Address, DestinationAreaID: p.n.in.DestinationAreaID,
		PostalCode: p.n.in.PostalCode, SubtotalIdr: subtotal, DiscountIdr: disc, ShippingCostIdr: p.rate.CostIDR,
		UniqueCode: int32(code), TransferAmountIdr: transfer, TotalWeightG: int32(p.weight), ShippingSnapshot: snapshot,
		CapDate: pgDate(p.capDate), ExpiresAt: p.expiresAt, IdempotencyKey: p.n.in.IdempotencyKey, CourierClass: string(p.rate.Class),
		DestLat: lat, DestLng: lng, EstShipDate: pgDate(p.estShip), RequestHash: p.n.hash, CreatedAt: p.now, VoucherID: voucherID, Note: noteOrNil(p.n.in.Note), AreaLabel: p.areaLabel,
	}, nil
}

// noteOrNil stores an empty (already trimmed) note as NULL.
func noteOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
