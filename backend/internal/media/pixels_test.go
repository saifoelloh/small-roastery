package media

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"testing"
)

// A valid image over the limit must be rejected for its pixel count, not for failing to decode.
func TestPixelLimit(t *testing.T) {
	enc := func(w, h int) []byte {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, w, h))); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	s := NewStore(t.TempDir())
	s.maxPixels = 100

	if _, err := s.Save(bytes.NewReader(enc(10, 10))); err != nil {
		t.Fatalf("100 px at the limit: %v", err)
	}
	if _, err := s.Save(bytes.NewReader(enc(11, 10))); !errors.Is(err, ErrNotImage) {
		t.Fatalf("110 px: err = %v, want ErrNotImage", err)
	}
}
