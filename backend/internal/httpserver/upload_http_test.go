package httpserver_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"smallroastery/internal/auth"
	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/httpserver"
	"smallroastery/internal/media"
	"smallroastery/internal/testutil"
)

func newUploadEnv(t *testing.T) catEnv {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC))
	svc := auth.NewService(pool, clk)
	pw, err := svc.CreateAdmin(t.Context(), "owner@roastery.id")
	if err != nil {
		t.Fatal(err)
	}
	e := env{h: httpserver.New(httpserver.Deps{
		Auth: svc, Catalog: catalog.NewService(pool, clk, catalog.NoStock{}),
		Media: media.NewStore(t.TempDir()), CookieSecure: true,
	}), password: pw}
	cookie, csrf := e.login(t)
	return catEnv{env: e, cookie: cookie, csrf: csrf}
}

func multipartBody(t *testing.T, field, filename string, content []byte) (string, io.Reader) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile(field, filename)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(content)
	w.Close()
	return w.FormDataContentType(), &buf
}

func (c catEnv) upload(field, filename string, content []byte, t *testing.T) *httptest.ResponseRecorder {
	ct, body := multipartBody(t, field, filename, content)
	req := httptest.NewRequest("POST", "/api/admin/uploads", body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("X-CSRF-Token", c.csrf)
	req.AddCookie(c.cookie)
	rec := httptest.NewRecorder()
	c.h.ServeHTTP(rec, req)
	return rec
}

func tinyPNG(t *testing.T) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestUploadHTTP(t *testing.T) {
	t.Run("[CAT-01] an uploaded image is stored, returned as /uploads/ path, and served publicly as JPEG", func(t *testing.T) {
		c := newUploadEnv(t)
		rec := c.upload("file", "../../evil.php", tinyPNG(t), t)
		if rec.Code != 201 {
			t.Fatalf("status %d: %s", rec.Code, rec.Body)
		}
		var out struct{ Path string }
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if !strings.HasPrefix(out.Path, "/uploads/") || strings.Contains(out.Path, "evil") {
			t.Fatalf("path = %q", out.Path)
		}
		got := c.do("GET", out.Path, "", nil, nil) // no session
		if got.Code != 200 || got.Header().Get("Content-Type") != "image/jpeg" {
			t.Fatalf("serve: %d %s", got.Code, got.Header().Get("Content-Type"))
		}
		if got.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(got.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("headers = %v", got.Header())
		}
	})

	t.Run("[CAT-01] non-images are 400 'invalid_image'; a missing file field is 400; oversize is 413", func(t *testing.T) {
		c := newUploadEnv(t)
		if rec := c.upload("file", "a.jpg", []byte("<html>not an image</html>"), t); rec.Code != 400 || errCode(t, rec) != "invalid_image" {
			t.Fatalf("html: %d %s", rec.Code, rec.Body)
		}
		if rec := c.upload("other", "a.png", tinyPNG(t), t); rec.Code != 400 {
			t.Fatalf("wrong field: %d", rec.Code)
		}
		if rec := c.upload("file", "a.jpg", append(tinyPNG(t), make([]byte, media.MaxBytes)...), t); rec.Code != 413 || errCode(t, rec) != "too_large" {
			t.Fatalf("oversize: %d %s", rec.Code, rec.Body)
		}
	})

	t.Run("[ADM-01] uploading needs a session", func(t *testing.T) {
		c := newUploadEnv(t)
		ct, body := multipartBody(t, "file", "a.png", tinyPNG(t))
		req := httptest.NewRequest("POST", "/api/admin/uploads", body)
		req.Header.Set("Content-Type", ct)
		rec := httptest.NewRecorder()
		c.h.ServeHTTP(rec, req)
		if rec.Code != 401 {
			t.Fatalf("status %d", rec.Code)
		}
	})

	t.Run("only generated file names are served: no traversal, no listing, no unknown names", func(t *testing.T) {
		c := newUploadEnv(t)
		for _, path := range []string{"/uploads/", "/uploads/..%2f..%2fetc%2fpasswd", "/uploads/x.jpg", "/uploads/00000000000000000000000000000000.jpg", "/uploads/.upload-1"} {
			if rec := c.do("GET", path, "", nil, nil); rec.Code != 404 {
				t.Errorf("%s = %d, want 404", path, rec.Code)
			}
		}
	})
}
