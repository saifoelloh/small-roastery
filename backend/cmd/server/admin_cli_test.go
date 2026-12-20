package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"smallroastery/internal/auth"
	"smallroastery/internal/clock"
	"smallroastery/internal/testutil"
)

func newSvc(t *testing.T) *auth.Service {
	t.Helper()
	return auth.NewService(testutil.NewMigratedDB(t), clock.NewFake(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)))
}

// printedPassword extracts the password from the single "Password" line of stdout.
func printedPassword(t *testing.T, stdout string) string {
	t.Helper()
	var found []string
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "Password") {
			found = append(found, strings.TrimSpace(line[strings.LastIndex(line, ":")+1:]))
		}
	}
	if len(found) != 1 || found[0] == "" {
		t.Fatalf("want exactly one Password line, got %q in %q", found, stdout)
	}
	return found[0]
}

func TestAdminCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("[ADM-07] prints the generated password exactly once and it logs in", func(t *testing.T) {
		svc := newSvc(t)
		var out, errOut bytes.Buffer
		if err := adminCreate(ctx, svc, []string{"--email", "Owner@Roastery.id"}, &out, &errOut); err != nil {
			t.Fatal(err)
		}
		pw := printedPassword(t, out.String())
		if strings.Count(out.String(), pw) != 1 {
			t.Fatalf("password appears %d times in stdout", strings.Count(out.String(), pw))
		}
		if strings.Contains(errOut.String(), pw) {
			t.Fatal("password leaked to stderr")
		}
		if !strings.Contains(out.String(), "owner@roastery.id") {
			t.Fatalf("normalized email missing from output: %q", out.String())
		}
		if _, err := svc.Login(ctx, "owner@roastery.id", pw, "1.1.1.1"); err != nil {
			t.Fatalf("printed password does not log in: %v", err)
		}
	})

	t.Run("[ADM-07] a duplicate email fails and prints no password", func(t *testing.T) {
		svc := newSvc(t)
		var out, errOut bytes.Buffer
		_ = adminCreate(ctx, svc, []string{"--email", "a@b.com"}, &out, &errOut)
		out.Reset()
		err := adminCreate(ctx, svc, []string{"--email", "A@B.com"}, &out, &errOut)
		if err == nil || !strings.Contains(err.Error(), "already") {
			t.Fatalf("err = %v, want an 'already registered' error", err)
		}
		if strings.Contains(out.String(), "Password") {
			t.Fatalf("password printed on failure: %q", out.String())
		}
	})

	t.Run("[ADM-07] a missing or invalid email is a usage error", func(t *testing.T) {
		svc := newSvc(t)
		var out, errOut bytes.Buffer
		if err := adminCreate(ctx, svc, nil, &out, &errOut); err == nil {
			t.Fatal("missing --email accepted")
		}
		if err := adminCreate(ctx, svc, []string{"--email", "nope"}, &out, &errOut); err == nil {
			t.Fatal("invalid email accepted")
		}
		if strings.Contains(out.String(), "Password") {
			t.Fatal("password printed on failure")
		}
	})
}

func TestAdminResetPassword(t *testing.T) {
	ctx := context.Background()

	t.Run("[ADM-08] prints a new password once, old password stops working", func(t *testing.T) {
		svc := newSvc(t)
		var out, errOut bytes.Buffer
		if err := adminCreate(ctx, svc, []string{"--email", "a@b.com"}, &out, &errOut); err != nil {
			t.Fatal(err)
		}
		oldPW := printedPassword(t, out.String())
		out.Reset()

		if err := adminResetPassword(ctx, svc, []string{"--email", "a@b.com"}, &out, &errOut); err != nil {
			t.Fatal(err)
		}
		newPW := printedPassword(t, out.String())
		if newPW == oldPW {
			t.Fatal("same password after reset")
		}
		if _, err := svc.Login(ctx, "a@b.com", oldPW, "2.2.2.2"); err == nil {
			t.Fatal("old password still works")
		}
		if _, err := svc.Login(ctx, "a@b.com", newPW, "2.2.2.2"); err != nil {
			t.Fatalf("new password does not log in: %v", err)
		}
	})

	t.Run("[ADM-08] an unknown email fails and prints no password", func(t *testing.T) {
		svc := newSvc(t)
		var out, errOut bytes.Buffer
		if err := adminResetPassword(ctx, svc, []string{"--email", "ghost@b.com"}, &out, &errOut); err == nil {
			t.Fatal("unknown email accepted")
		}
		if strings.Contains(out.String(), "Password") {
			t.Fatalf("password printed on failure: %q", out.String())
		}
	})
}
