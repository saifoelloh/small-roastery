package shipping

import (
	"context"
	"encoding/json"
	"fmt"
)

// BiteshipConfig holds live credentials; they never leave this package.
type BiteshipConfig struct {
	APIKey  string
	BaseURL string
}

// BiteshipProvider is the live provider. HTTP is implemented in LIVE-01.
type BiteshipProvider struct{}

// NewBiteshipProvider refuses to build until live mode exists.
func NewBiteshipProvider(BiteshipConfig) (*BiteshipProvider, error) {
	return nil, ErrLiveNotEnabled
}

func (*BiteshipProvider) SearchAreas(context.Context, string) ([]Area, error) {
	return nil, ErrLiveNotEnabled
}

func (*BiteshipProvider) GetRates(context.Context, RateInput) ([]Rate, error) {
	return nil, ErrLiveNotEnabled
}

// String and GoString keep the API key out of logs and %v output.
func (*BiteshipProvider) String() string   { return "BiteshipProvider{}" }
func (*BiteshipProvider) GoString() string { return "BiteshipProvider{}" }

type wireRates struct {
	Pricing []wireCourier `json:"pricing"`
}

type wireCourier struct {
	CourierName        string `json:"courier_name"`
	CourierCode        string `json:"courier_code"`
	CourierServiceName string `json:"courier_service_name"`
	CourierServiceCode string `json:"courier_service_code"`
	Duration           string `json:"duration"`
	ServiceType        string `json:"service_type"`
	Type               string `json:"type"`
	Price              int64  `json:"price"`
}

type wireArea struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	PostalCode int     `json:"postal_code"`
	Lat        float64 `json:"latitude"`
	Lng        float64 `json:"longitude"`
	Level1     string  `json:"administrative_division_level_1_name"`
	Level2     string  `json:"administrative_division_level_2_name"`
	Level3     string  `json:"administrative_division_level_3_name"`
	Level4     string  `json:"administrative_division_level_4_name"`
}

type wireAreas struct {
	Areas []wireArea `json:"areas"`
}

func (c wireCourier) class() Class {
	if c.Type == "instant" || c.ServiceType == "same_day" {
		return ClassInstant
	}
	return ClassRegular
}

// ParseBiteshipRates maps a /v1/rates/couriers response to Rates.
func ParseBiteshipRates(raw []byte) ([]Rate, error) {
	var w wireRates
	if err := json.Unmarshal(raw, &w); err != nil {
		return nil, fmt.Errorf("parse rates response: %w", err)
	}
	out := make([]Rate, 0, len(w.Pricing))
	for _, c := range w.Pricing {
		out = append(out, Rate{
			Courier: c.CourierName, Service: c.CourierServiceName,
			Class: c.class(), CostIDR: c.Price, ETDText: c.Duration,
		})
	}
	return out, nil
}
