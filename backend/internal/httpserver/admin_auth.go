package httpserver

import (
	"context"
	"errors"
	"net/http"
	"time"

	"smallroastery/internal/api"
	"smallroastery/internal/auth"
)

func (s *server) sessionBody(sess auth.Session) api.Session {
	var out api.Session
	out.Admin.Id = sess.AdminID
	out.Admin.Email = sess.Email
	out.CsrfToken = sess.CSRF
	return out
}

func (s *server) cookie(value string, expires time.Time, maxAge int) string {
	return (&http.Cookie{
		Name: sessionCookie, Value: value, Path: "/", Expires: expires, MaxAge: maxAge,
		HttpOnly: true, Secure: s.deps.CookieSecure, SameSite: http.SameSiteLaxMode,
	}).String()
}

func (s *server) AdminLogin(ctx context.Context, req api.AdminLoginRequestObject) (api.AdminLoginResponseObject, error) {
	if s.deps.Auth == nil {
		return nil, errNotImplemented
	}
	r, _ := ctx.Value(ctxRequest).(*http.Request)
	sess, err := s.deps.Auth.Login(ctx, req.Body.Email, req.Body.Password, clientIP(r, s.deps.TrustProxy))
	switch {
	case errors.Is(err, auth.ErrRateLimited):
		return nil, &apiError{http.StatusTooManyRequests, "rate_limited", "too many attempts, try again later"}
	case errors.Is(err, auth.ErrInvalidCredentials):
		return nil, &apiError{http.StatusUnauthorized, "invalid_credentials", "email or password is wrong"}
	case err != nil:
		return nil, err
	}
	c := s.cookie(sess.Token, sess.ExpiresAt, 0)
	return api.AdminLogin200JSONResponse{Body: s.sessionBody(sess), Headers: api.AdminLogin200ResponseHeaders{SetCookie: &c}}, nil
}

func (s *server) AdminLogout(ctx context.Context, _ api.AdminLogoutRequestObject) (api.AdminLogoutResponseObject, error) {
	sess := ctx.Value(ctxSession).(auth.Session)
	if err := s.deps.Auth.Logout(ctx, sess.Token); err != nil {
		return nil, err
	}
	c := s.cookie("", time.Unix(0, 0), -1)
	return api.AdminLogout204Response{Headers: api.AdminLogout204ResponseHeaders{SetCookie: &c}}, nil
}

func (s *server) AdminMe(ctx context.Context, _ api.AdminMeRequestObject) (api.AdminMeResponseObject, error) {
	return api.AdminMe200JSONResponse(s.sessionBody(ctx.Value(ctxSession).(auth.Session))), nil
}
