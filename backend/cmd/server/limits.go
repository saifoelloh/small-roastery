package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"smallroastery/internal/httpserver"
)

const maxOrderRateLimit = 100000

// orderLimits applies ORDER_RATE_LIMIT_PER_HOUR (unset keeps the default) to the POST /api/orders limit.
// Zero or negative would silently disable the guard, so any non-positive or non-integer value fails startup.
func orderLimits() (httpserver.OrderLimitsConfig, error) {
	cfg := httpserver.DefaultOrderLimits()
	raw := strings.TrimSpace(os.Getenv("ORDER_RATE_LIMIT_PER_HOUR"))
	if raw == "" {
		return cfg, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxOrderRateLimit {
		return cfg, fmt.Errorf("invalid ORDER_RATE_LIMIT_PER_HOUR %q: want an integer from 1 to %d", raw, maxOrderRateLimit)
	}
	cfg.Order.Limit = n
	return cfg, nil
}
