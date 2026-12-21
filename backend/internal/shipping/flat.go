package shipping

import (
	"context"
	"errors"
)

// FlatRateProvider is the fallback: one flat regular rate from settings.
// A cost <= 0 means "not configured" and yields no rates.
type FlatRateProvider struct{ costIDR int64 }

func NewFlatRateProvider(costIDR int64) *FlatRateProvider {
	return &FlatRateProvider{costIDR: costIDR}
}

func (*FlatRateProvider) SearchAreas(context.Context, string) ([]Area, error) {
	return nil, errors.New("flat rate provider cannot search areas")
}

func (f *FlatRateProvider) GetRates(context.Context, RateInput) ([]Rate, error) {
	if f.costIDR <= 0 {
		return nil, nil
	}
	return []Rate{{Courier: "Flat", Service: "Tarif flat", Class: ClassRegular, CostIDR: f.costIDR, ETDText: "", IsFallback: true}}, nil
}
