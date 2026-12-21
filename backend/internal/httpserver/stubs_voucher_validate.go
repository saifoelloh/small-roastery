package httpserver

import (
	"context"

	"smallroastery/internal/api"
)

// Placeholder until the voucher module (W1-B) implements it; delete this file then.
// It used to live in stubs_shipping.go, which the shipping handlers replaced.

func (*server) ValidateVoucher(context.Context, api.ValidateVoucherRequestObject) (api.ValidateVoucherResponseObject, error) {
	return nil, errNotImplemented
}
