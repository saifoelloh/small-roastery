package auth_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/auth"
	"smallroastery/internal/clock"
	"smallroastery/internal/testutil"
)

var t0 = time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)

func newServiceWithPool(t *testing.T) (*auth.Service, *clock.Fake, *pgxpool.Pool) {
	t.Helper()
	clk := clock.NewFake(t0)
	pool := testutil.NewMigratedDB(t)
	return auth.NewService(pool, clk), clk, pool
}

func newService(t *testing.T) (*auth.Service, *clock.Fake) {
	t.Helper()
	svc, clk, _ := newServiceWithPool(t)
	return svc, clk
}

func TestCreateAdmin(t *testing.T) {
	ctx := context.Background()

	t.Run("[ADM-07] returns a generated password that logs in, stored only as a hash", func(t *testing.T) {
		svc, _, pool := newServiceWithPool(t)
		pw, err := svc.CreateAdmin(ctx, "Owner@Roastery.id")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Login(ctx, "owner@roastery.id", pw, "1.1.1.1"); err != nil {
			t.Fatalf("login with generated password: %v", err)
		}
		var hash string
		if err := pool.QueryRow(ctx, `SELECT password_hash FROM admin_users WHERE email = $1`, "owner@roastery.id").Scan(&hash); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(hash, pw) || !strings.HasPrefix(hash, "$argon2id$") {
			t.Fatalf("stored value %q is not an argon2id hash", hash)
		}
	})

	t.Run("[ADM-07] rejects a duplicate email regardless of case", func(t *testing.T) {
		svc, _ := newService(t)
		if _, err := svc.CreateAdmin(ctx, "a@b.com"); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.CreateAdmin(ctx, " A@B.COM "); !errors.Is(err, auth.ErrEmailTaken) {
			t.Fatalf("err = %v, want ErrEmailTaken", err)
		}
	})

	t.Run("[ADM-07] rejects an invalid email without creating anything", func(t *testing.T) {
		svc, _ := newService(t)
		if _, err := svc.CreateAdmin(ctx, "not-an-email"); !errors.Is(err, auth.ErrInvalidEmail) {
			t.Fatalf("err = %v, want ErrInvalidEmail", err)
		}
	})
}

func TestLogin(t *testing.T) {
	ctx := context.Background()

	t.Run("[ADM-01] wrong password and unknown email give the same error", func(t *testing.T) {
		svc, _ := newService(t)
		pw, _ := svc.CreateAdmin(ctx, "a@b.com")
		_, errWrong := svc.Login(ctx, "a@b.com", pw+"x", "1.1.1.1")
		_, errUnknown := svc.Login(ctx, "nobody@b.com", pw, "1.1.1.1")
		if !errors.Is(errWrong, auth.ErrInvalidCredentials) || !errors.Is(errUnknown, auth.ErrInvalidCredentials) {
			t.Fatalf("errors = %v / %v, want ErrInvalidCredentials for both", errWrong, errUnknown)
		}
	})

	t.Run("[ADM-01] the 11th attempt from one IP is rate limited, even with the right password", func(t *testing.T) {
		svc, _ := newService(t)
		pw, _ := svc.CreateAdmin(ctx, "a@b.com")
		for i := range 10 {
			if _, err := svc.Login(ctx, "a@b.com", "wrong", "9.9.9.9"); !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("attempt %d: %v", i+1, err)
			}
		}
		if _, err := svc.Login(ctx, "a@b.com", pw, "9.9.9.9"); !errors.Is(err, auth.ErrRateLimited) {
			t.Fatalf("err = %v, want ErrRateLimited", err)
		}
		if _, err := svc.Login(ctx, "a@b.com", pw, "8.8.8.8"); err != nil {
			t.Fatalf("another IP must still work: %v", err)
		}
	})

	t.Run("[ADM-01] the rate limit lifts after the window", func(t *testing.T) {
		svc, clk := newService(t)
		pw, _ := svc.CreateAdmin(ctx, "a@b.com")
		for range 10 {
			_, _ = svc.Login(ctx, "a@b.com", "wrong", "9.9.9.9")
		}
		clk.Advance(16 * time.Minute)
		if _, err := svc.Login(ctx, "a@b.com", pw, "9.9.9.9"); err != nil {
			t.Fatalf("after the window: %v", err)
		}
	})
}

func TestSessions(t *testing.T) {
	ctx := context.Background()

	var pool *pgxpool.Pool
	login := func(t *testing.T) (*auth.Service, *clock.Fake, auth.Session, string) {
		var svc *auth.Service
		var clk *clock.Fake
		svc, clk, pool = newServiceWithPool(t)
		pw, _ := svc.CreateAdmin(ctx, "a@b.com")
		s, err := svc.Login(ctx, "a@b.com", pw, "1.1.1.1")
		if err != nil {
			t.Fatal(err)
		}
		return svc, clk, s, pw
	}

	t.Run("[ADM-01] a session authenticates and carries the CSRF token", func(t *testing.T) {
		svc, _, s, _ := login(t)
		got, err := svc.Authenticate(ctx, s.Token)
		if err != nil || got.Email != "a@b.com" || got.CSRF == "" || got.CSRF != s.CSRF {
			t.Fatalf("Authenticate = %+v, %v", got, err)
		}
	})

	t.Run("[ADM-01] the raw token is never stored", func(t *testing.T) {
		_, _, s, _ := login(t)
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM admin_sessions WHERE token_hash = $1 OR csrf_token = $2`, []byte(s.Token), s.Token).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Fatal("raw session token found in the database")
		}
	})

	t.Run("[ADM-01] garbage and empty tokens are unauthenticated", func(t *testing.T) {
		svc, _, _, _ := login(t)
		for _, tok := range []string{"", "garbage", strings.Repeat("A", 43)} {
			if _, err := svc.Authenticate(ctx, tok); !errors.Is(err, auth.ErrUnauthenticated) {
				t.Fatalf("token %q: err = %v", tok, err)
			}
		}
	})

	t.Run("[ADM-01] a session expires after 7 days", func(t *testing.T) {
		svc, clk, s, _ := login(t)
		clk.Advance(7*24*time.Hour - time.Second)
		if _, err := svc.Authenticate(ctx, s.Token); err != nil {
			t.Fatalf("1s before expiry: %v", err)
		}
		clk.Advance(2 * time.Second)
		if _, err := svc.Authenticate(ctx, s.Token); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("after expiry: err = %v", err)
		}
	})

	t.Run("[ADM-01] logout invalidates the session", func(t *testing.T) {
		svc, _, s, _ := login(t)
		if err := svc.Logout(ctx, s.Token); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Authenticate(ctx, s.Token); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestResetPassword(t *testing.T) {
	ctx := context.Background()

	t.Run("[ADM-08] new password works, old one and old sessions do not", func(t *testing.T) {
		svc, _ := newService(t)
		oldPW, _ := svc.CreateAdmin(ctx, "a@b.com")
		s, _ := svc.Login(ctx, "a@b.com", oldPW, "1.1.1.1")

		newPW, err := svc.ResetPassword(ctx, "A@b.com")
		if err != nil {
			t.Fatal(err)
		}
		if newPW == oldPW {
			t.Fatal("reset returned the same password")
		}
		if _, err := svc.Login(ctx, "a@b.com", oldPW, "2.2.2.2"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("old password: err = %v", err)
		}
		if _, err := svc.Login(ctx, "a@b.com", newPW, "2.2.2.2"); err != nil {
			t.Fatalf("new password: %v", err)
		}
		if _, err := svc.Authenticate(ctx, s.Token); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("old session still valid: err = %v", err)
		}
	})

	t.Run("[ADM-08] an unknown email is rejected", func(t *testing.T) {
		svc, _ := newService(t)
		if _, err := svc.ResetPassword(ctx, "nobody@b.com"); !errors.Is(err, auth.ErrNotFound) {
			t.Fatalf("err = %v, want ErrNotFound", err)
		}
	})
}
