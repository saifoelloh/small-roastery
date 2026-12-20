// Package media validates, normalises, and stores uploaded product images.
package media

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // register PNG decoder
	"io"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register WebP decoder
)

const (
	MaxBytes     = 5 << 20
	maxPixels    = 36_000_000
	maxDimension = 1600
	jpegQuality  = 82
)

var (
	ErrNotImage = errors.New("not a supported image (JPEG, PNG, or WebP)")
	ErrTooLarge = errors.New("image is larger than 5 MB")
)

// Store writes normalised images into one directory; files are served under /uploads/.
type Store struct {
	dir       string
	maxPixels int
}

// Dir is where stored files live.
func (s *Store) Dir() string { return s.dir }

func NewStore(dir string) *Store { return &Store{dir: dir, maxPixels: maxPixels} }

// Save validates the content (never the client-supplied name or type), scales it to at most
// maxDimension, flattens transparency onto white, stores it as JPEG under a random name, and
// returns the public path.
func (s *Store) Save(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxBytes {
		return "", ErrTooLarge
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > s.maxPixels {
		return "", ErrNotImage
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", ErrNotImage
	}

	w, h := cfg.Width, cfg.Height
	if w > maxDimension || h > maxDimension {
		if w >= h {
			w, h = maxDimension, h*maxDimension/w
		} else {
			w, h = w*maxDimension/h, maxDimension
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, xdraw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)

	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return "", fmt.Errorf("encode: %w", err)
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return "", err
	}
	name := hex.EncodeToString(id) + ".jpg"
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(s.dir, ".upload-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // gone after the rename
	if _, err := tmp.Write(out.Bytes()); err != nil {
		tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(s.dir, name)); err != nil {
		return "", err
	}
	return "/uploads/" + name, nil
}
