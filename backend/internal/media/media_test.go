package media_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"smallroastery/internal/media"
)

func pngBytes(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// pngClaiming returns a 1x1 PNG whose IHDR claims w x h, so the size check can be tested without
// allocating a huge image. Decoding the pixels would fail, which proves the check runs first.
func pngClaiming(t *testing.T, w, h int) []byte {
	t.Helper()
	data := pngBytes(t, 1, 1, color.White)
	binary.BigEndian.PutUint32(data[16:], uint32(w))
	binary.BigEndian.PutUint32(data[20:], uint32(h))
	binary.BigEndian.PutUint32(data[29:], crc32.ChecksumIEEE(data[12:29]))
	return data
}

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func load(t *testing.T, dir, urlPath string) image.Config {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, filepath.Base(urlPath)))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || format != "jpeg" {
		t.Fatalf("stored file: format %q, err %v, want jpeg", format, err)
	}
	return cfg
}

func TestSave(t *testing.T) {
	t.Run("[CAT-01] accepts PNG and JPEG, stores a JPEG under /uploads/ with a random name", func(t *testing.T) {
		dir := t.TempDir()
		s := media.NewStore(dir)
		a, err := s.Save(bytes.NewReader(pngBytes(t, 100, 80, color.NRGBA{200, 10, 10, 255})))
		if err != nil {
			t.Fatal(err)
		}
		b, err := s.Save(bytes.NewReader(jpegBytes(t, 100, 80)))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{a, b} {
			if !strings.HasPrefix(p, "/uploads/") || !strings.HasSuffix(p, ".jpg") {
				t.Fatalf("path = %q", p)
			}
			if cfg := load(t, dir, p); cfg.Width != 100 || cfg.Height != 80 {
				t.Fatalf("small image was resized to %dx%d", cfg.Width, cfg.Height)
			}
		}
		if a == b {
			t.Fatal("two uploads got the same name")
		}
	})

	t.Run("[NFR-05] large images are scaled down to at most 1600px, keeping the aspect ratio", func(t *testing.T) {
		dir := t.TempDir()
		p, err := media.NewStore(dir).Save(bytes.NewReader(pngBytes(t, 3200, 1600, color.NRGBA{1, 2, 3, 255})))
		if err != nil {
			t.Fatal(err)
		}
		if cfg := load(t, dir, p); cfg.Width != 1600 || cfg.Height != 800 {
			t.Fatalf("size = %dx%d, want 1600x800", cfg.Width, cfg.Height)
		}
	})

	t.Run("[NFR-05] transparent PNG is flattened onto white, not black", func(t *testing.T) {
		dir := t.TempDir()
		p, err := media.NewStore(dir).Save(bytes.NewReader(pngBytes(t, 8, 8, color.NRGBA{0, 0, 0, 0})))
		if err != nil {
			t.Fatal(err)
		}
		f, _ := os.Open(filepath.Join(dir, filepath.Base(p)))
		defer f.Close()
		img, err := jpeg.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		r, g, b, _ := img.At(4, 4).RGBA()
		if r>>8 < 240 || g>>8 < 240 || b>>8 < 240 {
			t.Fatalf("pixel = %d,%d,%d, want near white", r>>8, g>>8, b>>8)
		}
	})

	t.Run("[CAT-01] content that is not a supported image is rejected whatever the client calls it", func(t *testing.T) {
		s := media.NewStore(t.TempDir())
		cases := map[string][]byte{
			"text":       []byte("hello, I am definitely a jpeg"),
			"html":       []byte("<html><script>alert(1)</script></html>"),
			"svg":        []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
			"empty":      {},
			"gif":        []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"),
			"truncated":  pngBytes(t, 50, 50, color.White)[:40],
			"pdf":        []byte("%PDF-1.4 ..."),
			"png header": []byte("\x89PNG\r\n\x1a\nnot really"),
		}
		for name, data := range cases {
			if _, err := s.Save(bytes.NewReader(data)); !errors.Is(err, media.ErrNotImage) {
				t.Errorf("%s: err = %v, want ErrNotImage", name, err)
			}
		}
	})

	t.Run("[NFR-05] files over 5 MB are rejected", func(t *testing.T) {
		s := media.NewStore(t.TempDir())
		big := append(jpegBytes(t, 10, 10), make([]byte, media.MaxBytes)...)
		if _, err := s.Save(bytes.NewReader(big)); !errors.Is(err, media.ErrTooLarge) {
			t.Fatalf("err = %v, want ErrTooLarge", err)
		}
	})

	t.Run("[NFR-05] images with an absurd pixel count are rejected before decoding", func(t *testing.T) {
		s := media.NewStore(t.TempDir())
		if _, err := s.Save(bytes.NewReader(pngClaiming(t, 7000, 7000))); !errors.Is(err, media.ErrNotImage) {
			t.Fatalf("err = %v, want ErrNotImage for a 49 MP image", err)
		}
	})

	t.Run("nothing is written for rejected uploads", func(t *testing.T) {
		dir := t.TempDir()
		s := media.NewStore(dir)
		_, _ = s.Save(strings.NewReader("nope"))
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("%d files left behind", len(entries))
		}
	})
}
