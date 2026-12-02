package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // decoders for image.Decode
	"io"
	"net/http"

	"github.com/oklog/ulid/v2"
	"golang.org/x/image/draw"
	"golang.org/x/image/webp"

	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

const avatarSize = 256 // px; shown at most 96 CSS px, so this covers 2x screens

// Avatar stores a profile photo for any signed-in member and sets it on their profile.
// The image is cropped to a centered square and re-encoded as JPEG, which drops all metadata.
func (s *Service) Avatar(ctx context.Context, actor *auth.Actor, r io.Reader) (string, error) {
	if actor == nil {
		return "", apperr.ErrForbidden
	}
	if _, err := s.users.Get(ctx, actor.UserID); errors.Is(err, apperr.ErrNotFound) {
		return "", apperr.ErrForbidden
	} else if err != nil {
		return "", err
	}
	data, err := io.ReadAll(io.LimitReader(r, MaxBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > MaxBytes {
		return "", apperr.Invalid("photo", "That image is over 5 MB. Try a smaller one.")
	}
	sq, err := squareAvatar(data)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, sq, &jpeg.Options{Quality: 88}); err != nil {
		return "", err
	}
	// shortcut: replaced photos stay in storage; add a cleanup job if storage use matters.
	url, err := s.store.Put(ctx, "avatars/"+actor.UserID+"/"+ulid.Make().String()+".jpg", "image/jpeg", &buf)
	if err != nil {
		return "", err
	}
	return url, s.users.SetAvatar(ctx, actor, &url)
}

// squareAvatar decodes a JPEG, PNG or WebP and returns its centered square, scaled to avatarSize.
// shortcut: EXIF orientation is ignored, so some phone JPEGs come out sideways; read the tag if people hit it.
func squareAvatar(data []byte) (image.Image, error) {
	bad := apperr.Invalid("photo", "That file type isn’t supported. Use a JPEG, PNG or WebP image.")
	ct := http.DetectContentType(data)
	var cfg image.Config
	var err error
	switch ct {
	case "image/jpeg", "image/png":
		cfg, _, err = image.DecodeConfig(bytes.NewReader(data))
	case "image/webp":
		cfg, err = webp.DecodeConfig(bytes.NewReader(data))
	default:
		return nil, bad
	}
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		return nil, apperr.Invalid("photo", "That image file looks damaged")
	}
	if cfg.Width*cfg.Height > maxPixels {
		return nil, apperr.Invalid("photo", "That image is too large; try a smaller one")
	}
	var src image.Image
	if ct == "image/webp" {
		src, err = webp.Decode(bytes.NewReader(data))
	} else {
		src, _, err = image.Decode(bytes.NewReader(data))
	}
	if err != nil {
		return nil, apperr.Invalid("photo", "That image file looks damaged")
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	crop := image.Rect(0, 0, side, side).Add(b.Min).Add(image.Pt((b.Dx()-side)/2, (b.Dy()-side)/2))
	out := image.NewRGBA(image.Rect(0, 0, avatarSize, avatarSize))
	draw.CatmullRom.Scale(out, out.Bounds(), src, crop, draw.Src, nil)
	return out, nil
}
