package main

import (
	"strings"
	"testing"
	"time"

	"smallroastery/internal/httpserver"
)

func TestOrderLimitsFromEnv(t *testing.T) { // CHK-08
	t.Run("[CHK-08] unset or empty keeps the default of 10 orders per hour", func(t *testing.T) {
		for _, env := range []string{"", "  "} {
			t.Setenv("ORDER_RATE_LIMIT_PER_HOUR", env)
			cfg, err := orderLimits()
			if err != nil || cfg.Order.Limit != 10 || cfg.Order.Window != time.Hour {
				t.Fatalf("env %q: %+v %v", env, cfg.Order, err)
			}
		}
	})
	t.Run("[CHK-08] a valid value changes only the order limit", func(t *testing.T) {
		t.Setenv("ORDER_RATE_LIMIT_PER_HOUR", "250")
		cfg, err := orderLimits()
		if err != nil || cfg.Order.Limit != 250 || cfg.Order.Window != time.Hour {
			t.Fatalf("%+v %v", cfg.Order, err)
		}
		if def := (httpserver.DefaultOrderLimits()); cfg.Lookup != def.Lookup || cfg.Claim != def.Claim || cfg.Voucher != def.Voucher {
			t.Fatalf("other limits changed: %+v", cfg)
		}
	})
	t.Run("[CHK-08] an invalid value fails startup and names the variable", func(t *testing.T) {
		for _, env := range []string{"0", "-5", "abc", "10.5", "1e3", "10 per hour", "99999999999999999999", "100001"} {
			t.Setenv("ORDER_RATE_LIMIT_PER_HOUR", env)
			if _, err := orderLimits(); err == nil || !strings.Contains(err.Error(), "ORDER_RATE_LIMIT_PER_HOUR") {
				t.Errorf("env %q: err = %v", env, err)
			}
		}
	})
	t.Run("[CHK-08] the upper bound itself is accepted", func(t *testing.T) {
		t.Setenv("ORDER_RATE_LIMIT_PER_HOUR", "100000")
		if cfg, err := orderLimits(); err != nil || cfg.Order.Limit != 100000 {
			t.Fatalf("%+v %v", cfg.Order, err)
		}
	})
}
