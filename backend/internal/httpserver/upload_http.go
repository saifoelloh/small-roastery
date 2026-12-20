package httpserver

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"regexp"

	"smallroastery/internal/api"
	"smallroastery/internal/media"
)

// maxRequestBody caps every request body; the image limit (media.MaxBytes) is lower.
const maxRequestBody = 8 << 20

func (s *server) AdminUploadImage(ctx context.Context, req api.AdminUploadImageRequestObject) (api.AdminUploadImageResponseObject, error) {
	if s.deps.Media == nil {
		return nil, errNotImplemented
	}
	for {
		part, err := req.Body.NextPart()
		if errors.Is(err, io.EOF) {
			return nil, &apiError{http.StatusBadRequest, "validation", "multipart field \"file\" is required"}
		}
		if err != nil {
			return nil, &apiError{http.StatusBadRequest, "bad_request", "malformed multipart body"}
		}
		if part.FormName() != "file" {
			continue
		}
		path, err := s.deps.Media.Save(part)
		switch {
		case errors.Is(err, media.ErrTooLarge):
			return nil, &apiError{http.StatusRequestEntityTooLarge, "too_large", "image must be 5 MB or smaller"}
		case errors.Is(err, media.ErrNotImage):
			return nil, &apiError{http.StatusBadRequest, "invalid_image", "file must be a JPEG, PNG, or WebP image"}
		case err != nil:
			return nil, err
		}
		return api.AdminUploadImage201JSONResponse{Path: path}, nil
	}
}

var uploadName = regexp.MustCompile(`^[0-9a-f]{32}\.jpg$`)

// serveUpload serves only files this server generated (random 32-hex names), never directories.
func (s *server) serveUpload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if s.deps.Media == nil || !uploadName.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, filepath.Join(s.deps.Media.Dir(), name))
}
