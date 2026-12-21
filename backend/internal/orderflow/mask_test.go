package orderflow_test

import (
	"testing"

	"smallroastery/internal/orderflow"
)

func TestMasking(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"6281234567890", "****7890"},
		{"628123456789", "****6789"},
		{"7890", "****7890"},
		{"", "****"},
		{"12", "****12"},
	} {
		if got := orderflow.MaskPhone(c.in); got != c.want {
			t.Errorf("[ORD-05] MaskPhone(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"budi@example.com", "b***@example.com"},
		{"ab@x.id", "a***@x.id"},
		{"a@b.co", "***@b.co"},
		{"Ünal@example.com", "Ü***@example.com"},
		{"nodomain", "***"},
		{"", "***"},
	} {
		if got := orderflow.MaskEmail(c.in); got != c.want {
			t.Errorf("[ORD-05] MaskEmail(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
