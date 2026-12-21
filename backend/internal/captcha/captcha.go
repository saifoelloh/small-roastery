// Package captcha verifies the checkout captcha token (CHK-08). Live Turnstile is LIVE-03.
package captcha

import (
	"context"
	"errors"
	"fmt"
)

// DevToken is the only token the fake verifier accepts.
const DevToken = "dev-ok"

// ErrInvalid means the token was missing, wrong or rejected.
var ErrInvalid = errors.New("captcha: invalid token")

type Verifier interface {
	Verify(ctx context.Context, token, ip string) error
}

type FakeVerifier struct{}

func NewFakeVerifier() FakeVerifier { return FakeVerifier{} }

func (FakeVerifier) Verify(_ context.Context, token, _ string) error {
	if token != DevToken {
		return ErrInvalid
	}
	return nil
}

// TurnstileVerifier is a stub until LIVE-03.
type TurnstileVerifier struct{}

func NewTurnstileVerifier() TurnstileVerifier { return TurnstileVerifier{} }

func (TurnstileVerifier) Verify(context.Context, string, string) error {
	return errors.New("captcha: live mode not enabled")
}

// New picks a verifier by PROVIDER_MODE ("" means fake).
func New(mode string) (Verifier, error) {
	switch mode {
	case "", "fake":
		return NewFakeVerifier(), nil
	case "live":
		return NewTurnstileVerifier(), nil
	default:
		return nil, fmt.Errorf("captcha: unknown provider mode %q", mode)
	}
}
