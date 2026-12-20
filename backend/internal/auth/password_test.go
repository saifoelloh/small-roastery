package auth_test

import (
	"strings"
	"testing"

	"smallroastery/internal/auth"
)

func TestGeneratePassword(t *testing.T) {
	t.Run("[ADM-07] is at least 20 characters from an alphabet without ambiguous characters", func(t *testing.T) {
		for range 200 {
			pw, err := auth.GeneratePassword()
			if err != nil {
				t.Fatal(err)
			}
			if len(pw) < 20 {
				t.Fatalf("len = %d, want >= 20", len(pw))
			}
			if strings.ContainsAny(pw, "0O1lIo") {
				t.Fatalf("password %q contains an ambiguous character", pw)
			}
			for _, r := range pw {
				if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '2' && r <= '9') {
					t.Fatalf("password %q contains %q outside the alphabet", pw, r)
				}
			}
		}
	})

	t.Run("[ADM-07] differs on every call", func(t *testing.T) {
		seen := map[string]bool{}
		for range 500 {
			pw, _ := auth.GeneratePassword()
			if seen[pw] {
				t.Fatalf("duplicate password %q", pw)
			}
			seen[pw] = true
		}
	})
}

func TestHashPassword(t *testing.T) {
	t.Run("[ADM-07] verifies the right password and rejects others", func(t *testing.T) {
		h, err := auth.HashPassword("correct horse")
		if err != nil {
			t.Fatal(err)
		}
		if !auth.VerifyPassword(h, "correct horse") {
			t.Fatal("right password rejected")
		}
		for _, bad := range []string{"", "correct hors", "Correct horse", "correct horse "} {
			if auth.VerifyPassword(h, bad) {
				t.Fatalf("wrong password %q accepted", bad)
			}
		}
	})

	t.Run("[ADM-07] uses argon2id with a random salt and never contains the password", func(t *testing.T) {
		a, _ := auth.HashPassword("same")
		b, _ := auth.HashPassword("same")
		if a == b {
			t.Fatal("identical hashes: salt is not random")
		}
		if !strings.HasPrefix(a, "$argon2id$") {
			t.Fatalf("hash %q is not argon2id", a)
		}
		if strings.Contains(a, "same") {
			t.Fatal("hash contains the password")
		}
	})

	t.Run("malformed hashes never verify", func(t *testing.T) {
		for _, h := range []string{"", "plain", "$argon2id$", "$argon2id$v=19$m=1,t=1,p=1$x$y", "$bcrypt$x"} {
			if auth.VerifyPassword(h, "anything") {
				t.Fatalf("malformed hash %q verified", h)
			}
		}
	})
}

func TestNormalizeEmail(t *testing.T) {
	good := map[string]string{
		"a@b.com":           "a@b.com",
		"  A@B.com ":        "a@b.com",
		"Owner@Roastery.ID": "owner@roastery.id",
	}
	for in, want := range good {
		got, err := auth.NormalizeEmail(in)
		if err != nil || got != want {
			t.Errorf("NormalizeEmail(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "   ", "no-at", "a@", "@b.com", "a b@c.com", "Name <a@b.com>", "a@b.com, c@d.com"} {
		if _, err := auth.NormalizeEmail(bad); err == nil {
			t.Errorf("NormalizeEmail(%q) accepted", bad)
		}
	}
}
