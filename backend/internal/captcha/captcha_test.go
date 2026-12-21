package captcha_test

import (
	"context"
	"errors"
	"testing"

	"smallroastery/internal/captcha"
)

func TestFakeVerifier_CHK08(t *testing.T) {
	ctx := context.Background()
	v := captcha.NewFakeVerifier()
	if err := v.Verify(ctx, "dev-ok", "1.2.3.4"); err != nil {
		t.Fatalf("dev-ok rejected: %v", err)
	}
	for _, bad := range []string{"", "dev-OK", "dev-ok ", "other", "dev-ok2"} {
		if err := v.Verify(ctx, bad, "1.2.3.4"); !errors.Is(err, captcha.ErrInvalid) {
			t.Errorf("token %q: err = %v, want ErrInvalid", bad, err)
		}
	}
}

func TestTurnstileStub_CHK08(t *testing.T) {
	err := captcha.NewTurnstileVerifier().Verify(context.Background(), "dev-ok", "1.2.3.4")
	if err == nil || err.Error() != "captcha: live mode not enabled" {
		t.Fatalf("err = %v", err)
	}
	if errors.Is(err, captcha.ErrInvalid) {
		t.Fatal("a disabled provider must not look like a bad token")
	}
}

func TestNew_CHK08(t *testing.T) {
	for _, mode := range []string{"", "fake"} {
		v, err := captcha.New(mode)
		if err != nil || v.Verify(context.Background(), "dev-ok", "ip") != nil || v.Verify(context.Background(), "nope", "ip") == nil {
			t.Fatalf("mode %q: v=%v err=%v", mode, v, err)
		}
	}
	if v, err := captcha.New("live"); err != nil || v == nil {
		t.Fatalf("live: %v %v", v, err)
	}
	if _, err := captcha.New("bogus"); err == nil {
		t.Fatal("unknown mode accepted")
	}
}
