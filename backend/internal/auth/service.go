package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
	"smallroastery/internal/ratelimit"
)

var (
	ErrInvalidEmail       = errors.New("invalid email")
	ErrEmailTaken         = errors.New("email already registered")
	ErrNotFound           = errors.New("admin not found")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrRateLimited        = errors.New("too many login attempts")
	ErrUnauthenticated    = errors.New("not authenticated")
)

const (
	sessionTTL      = 7 * 24 * time.Hour
	loginWindow     = 15 * time.Minute
	loginPerIP      = 10
	loginPerAccount = 30
)

// Session is an authenticated admin session. Token is only populated by Login.
type Session struct {
	Token     string
	CSRF      string
	AdminID   uuid.UUID
	Email     string
	ExpiresAt time.Time
}

// Service owns admin accounts and sessions.
type Service struct {
	pool      *pgxpool.Pool
	q         *dbgen.Queries
	clk       clock.Clock
	byIP      *ratelimit.Limiter
	byAccount *ratelimit.Limiter

	dummyOnce sync.Once
	dummyHash string
}

func NewService(pool *pgxpool.Pool, clk clock.Clock) *Service {
	return &Service{
		pool:      pool,
		q:         dbgen.New(pool),
		clk:       clk,
		byIP:      ratelimit.New(clk, loginPerIP, loginWindow),
		byAccount: ratelimit.New(clk, loginPerAccount, loginWindow),
	}
}

// CreateAdmin registers an admin and returns the generated password, shown once by the caller.
func (s *Service) CreateAdmin(ctx context.Context, email string) (string, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", err
	}
	password, hash, err := newCredentials()
	if err != nil {
		return "", err
	}
	if _, err := s.q.CreateAdminUser(ctx, dbgen.CreateAdminUserParams{Email: email, PasswordHash: hash}); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return "", ErrEmailTaken
		}
		return "", err
	}
	return password, nil
}

// ResetPassword sets a new generated password and revokes every session of the account.
func (s *Service) ResetPassword(ctx context.Context, email string) (string, error) {
	email, err := NormalizeEmail(email)
	if err != nil {
		return "", err
	}
	admin, err := s.q.GetAdminByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	password, hash, err := newCredentials()
	if err != nil {
		return "", err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // rollback after commit is a no-op
	q := s.q.WithTx(tx)
	if _, err := q.UpdateAdminPassword(ctx, dbgen.UpdateAdminPasswordParams{ID: admin.ID, PasswordHash: hash, PasswordChangedAt: s.clk.Now()}); err != nil {
		return "", err
	}
	if err := q.DeleteSessionsByAdmin(ctx, admin.ID); err != nil {
		return "", err
	}
	return password, tx.Commit(ctx)
}

// Login verifies credentials and opens a session. Unknown email and wrong password are indistinguishable.
func (s *Service) Login(ctx context.Context, email, password, ip string) (Session, error) {
	if !s.byIP.Allow(ip) {
		return Session{}, ErrRateLimited
	}
	normalized, emailErr := NormalizeEmail(email)
	if emailErr == nil && !s.byAccount.Allow(normalized) {
		return Session{}, ErrRateLimited
	}

	var admin dbgen.AdminUser
	found := false
	if emailErr == nil {
		a, err := s.q.GetAdminByEmail(ctx, normalized)
		switch {
		case err == nil:
			admin, found = a, true
		case !errors.Is(err, pgx.ErrNoRows):
			return Session{}, err
		}
	}
	if !found {
		VerifyPassword(s.dummy(), password) // equalize timing so unknown emails are not detectable
		return Session{}, ErrInvalidCredentials
	}
	if !VerifyPassword(admin.PasswordHash, password) {
		return Session{}, ErrInvalidCredentials
	}

	token, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	csrf, err := randomToken()
	if err != nil {
		return Session{}, err
	}
	now := s.clk.Now()
	expires := now.Add(sessionTTL)
	if _, err := s.q.CreateSession(ctx, dbgen.CreateSessionParams{
		AdminID: admin.ID, TokenHash: hashToken(token), CsrfToken: csrf, CreatedAt: now, ExpiresAt: expires,
	}); err != nil {
		return Session{}, err
	}
	return Session{Token: token, CSRF: csrf, AdminID: admin.ID, Email: admin.Email, ExpiresAt: expires}, nil
}

// Authenticate resolves a session token. Expired, unknown, and empty tokens return ErrUnauthenticated.
func (s *Service) Authenticate(ctx context.Context, token string) (Session, error) {
	if token == "" {
		return Session{}, ErrUnauthenticated
	}
	row, err := s.q.GetSessionByTokenHash(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrUnauthenticated
	}
	if err != nil {
		return Session{}, err
	}
	if !row.ExpiresAt.After(s.clk.Now()) {
		return Session{}, ErrUnauthenticated
	}
	return Session{Token: token, CSRF: row.CsrfToken, AdminID: row.AdminID, Email: row.Email, ExpiresAt: row.ExpiresAt}, nil
}

// Logout deletes the session; unknown tokens are ignored.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.q.DeleteSessionByTokenHash(ctx, hashToken(token))
}

func (s *Service) dummy() string {
	s.dummyOnce.Do(func() { s.dummyHash, _ = HashPassword("dummy") })
	return s.dummyHash
}

func newCredentials() (password, hash string, err error) {
	if password, err = GeneratePassword(); err != nil {
		return "", "", err
	}
	if hash, err = HashPassword(password); err != nil {
		return "", "", err
	}
	return password, hash, nil
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
