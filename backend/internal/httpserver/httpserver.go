// Package httpserver wires the generated API interface to its handlers.
package httpserver

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"

	"smallroastery/internal/api"
	"smallroastery/internal/auth"
	"smallroastery/internal/catalog"
	"smallroastery/internal/media"
)

const (
	sessionCookie = "rs_session"
	csrfHeader    = "X-CSRF-Token"
)

// Deps are the collaborators handlers need. Zero values are valid for routes that do not use them.
type Deps struct {
	Auth         *auth.Service
	Catalog      *catalog.Service
	Media        *media.Store
	CookieSecure bool // Secure flag on the session cookie; off only for plain-http local development
	TrustProxy   bool // read the client IP from the rightmost X-Forwarded-For entry (behind Caddy)
}

type server struct {
	deps Deps
}

var errNotImplemented = errors.New("not implemented")

// apiError is turned into the JSON Error schema by the response error handler.
type apiError struct {
	status  int
	code    string
	message string
}

func (e *apiError) Error() string { return e.code }

type ctxKey int

const (
	ctxRequest ctxKey = iota
	ctxSession
)

// publicRoutes are the ServeMux patterns that need no session. Everything else is protected, so a
// new route is closed until it is listed here on purpose. A test compares this set with the
// operations that omit `security` in api/openapi.yaml.
var publicRoutes = map[string]bool{
	"GET /api/health":          true,
	"POST /api/admin/login":    true,
	"GET /api/products":        true,
	"GET /api/products/{slug}": true,
}

// New returns the HTTP handler serving every route declared in api/openapi.yaml.
func New(d Deps) http.Handler {
	s := &server{deps: d}
	strict := api.NewStrictHandlerWithOptions(s, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusBadRequest, "bad_request", "malformed request: "+err.Error())
		},
		ResponseErrorHandlerFunc: handleError,
	})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /uploads/{name}", s.serveUpload) // outside the generated routes, so public and unguarded
	return api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter:  mux,
		Middlewares: []api.MiddlewareFunc{s.guard},
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusBadRequest, "bad_request", err.Error())
		},
	})
}

func (s *server) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.Ok}, nil
}

// guard runs before the request body is parsed: it records the request for handlers (client IP),
// then authenticates protected routes and enforces the CSRF header on unsafe methods.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
		ctx := context.WithValue(r.Context(), ctxRequest, r)
		if publicRoutes[r.Pattern] {
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		unauthenticated := func() { writeError(w, http.StatusUnauthorized, "unauthenticated", "login required") }
		if s.deps.Auth == nil {
			unauthenticated()
			return
		}
		cookie, err := r.Cookie(sessionCookie)
		if err != nil {
			unauthenticated()
			return
		}
		sess, err := s.deps.Auth.Authenticate(ctx, cookie.Value)
		if errors.Is(err, auth.ErrUnauthenticated) {
			unauthenticated()
			return
		}
		if err != nil {
			handleError(w, r, err)
			return
		}
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if subtle.ConstantTimeCompare([]byte(r.Header.Get(csrfHeader)), []byte(sess.CSRF)) != 1 {
				writeError(w, http.StatusForbidden, "csrf_invalid", "missing or invalid CSRF token")
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(ctx, ctxSession, sess)))
	})
}

func handleError(w http.ResponseWriter, _ *http.Request, err error) {
	var ae *apiError
	switch {
	case errors.As(err, &ae):
		writeError(w, ae.status, ae.code, ae.message)
	case errors.Is(err, errNotImplemented):
		writeError(w, http.StatusNotImplemented, "not_implemented", "not implemented yet")
	default:
		slog.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(api.Error{Code: code, Message: message})
}

// clientIP returns the caller address used for rate limiting.
func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if parts := strings.Split(r.Header.Get("X-Forwarded-For"), ","); len(parts) > 0 {
			if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
				return ip
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
