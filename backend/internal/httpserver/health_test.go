package httpserver_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"smallroastery/internal/httpserver"
)

func TestHealth(t *testing.T) {
	t.Run("[NFR-03] GET /api/health returns 200 and status ok", func(t *testing.T) {
		rec := httptest.NewRecorder()
		httpserver.New(httpserver.Deps{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := strings.TrimSpace(rec.Body.String()); got != `{"status":"ok"}` {
			t.Fatalf("body = %s", got)
		}
	})

	t.Run("[NFR-03] POST /api/health is rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		httpserver.New(httpserver.Deps{}).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/health", nil))

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
	})
}
