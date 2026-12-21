package main

import (
	"errors"
	"fmt"
	"os"

	"smallroastery/internal/shipping"
)

// providerMode reads PROVIDER_MODE ("" means fake). Live adapters arrive with LIVE-01..03,
// so live refuses to start instead of silently falling back to fakes.
func providerMode() (string, error) {
	switch m := os.Getenv("PROVIDER_MODE"); m {
	case "", "fake":
		return "fake", nil
	case "live":
		return "", errors.New("PROVIDER_MODE=live: live mode is not enabled yet (LIVE-01..03); use PROVIDER_MODE=fake")
	default:
		return "", fmt.Errorf("unknown PROVIDER_MODE %q (want fake or live)", m)
	}
}

// devRoutesEnabled is true only for DEV_ROUTES=1; httpserver additionally requires fake mode.
func devRoutesEnabled() bool { return os.Getenv("DEV_ROUTES") == "1" }

// shippingProvider picks the courier-rate provider from PROVIDER_MODE. Only the fake exists until LIVE-01.
func shippingProvider(mode string) (shipping.Provider, error) {
	switch mode {
	case "", "fake":
		return shipping.NewFakeProvider()
	case "live":
		return nil, fmt.Errorf("PROVIDER_MODE=live is not available yet (see LIVE-01 in docs/implementation-plan.md); use PROVIDER_MODE=fake")
	}
	return nil, fmt.Errorf("unknown PROVIDER_MODE %q: want fake", mode)
}
