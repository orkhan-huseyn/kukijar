package media

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukilog/internal/feature/users"
	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	"github.com/orkhan-huseyn/kukilog/internal/platform/db/dbtest"
)

type fakeStore map[string][]byte

func (f fakeStore) Put(_ context.Context, path, _ string, body io.Reader) (string, error) {
	f[path], _ = io.ReadAll(body)
	return "https://cdn/" + path, nil
}

func pngBytes(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var buf bytes.Buffer
	png.Encode(&buf, img)
	return buf.Bytes()
}

// jpegWithEXIF inserts an APP1 Exif segment right after the SOI marker.
func jpegWithEXIF() []byte {
	var buf bytes.Buffer
	jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil)
	b := buf.Bytes()
	app1 := append([]byte{0xFF, 0xE1, 0x00, 0x10}, []byte("Exif\x00\x00GPSDATA!")...)
	return append(append(append([]byte{}, b[:2]...), app1...), b[2:]...)
}

func TestUpload(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	us := users.NewService(pool)
	store := fakeStore{}
	s := NewService(pool, store, us)
	a := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	us.Onboard(ctx, a, users.OnboardInput{Handle: "orkan", DisplayName: "O"})

	if _, err := s.Upload(ctx, a, bytes.NewReader(pngBytes(2, 2))); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("reader uploaded: %v", err)
	}
	pool.Exec(ctx, "UPDATE users SET can_post = true")

	img, err := s.Upload(ctx, a, bytes.NewReader(pngBytes(30, 20)))
	if err != nil || img.Width != 30 || img.Height != 20 || !strings.HasPrefix(img.URL, "https://cdn/"+a.UserID+"/") {
		t.Fatalf("png: %+v %v", img, err)
	}
	img, err = s.Upload(ctx, a, bytes.NewReader(jpegWithEXIF()))
	if err != nil {
		t.Fatalf("jpeg: %v", err)
	}
	stored := store[strings.TrimPrefix(img.URL, "https://cdn/")]
	if bytes.Contains(stored, []byte("GPSDATA")) {
		t.Fatal("EXIF survived re-encoding")
	}

	var ve *apperr.ValidationError
	for name, data := range map[string][]byte{
		"html":    []byte("<html><script>alert(1)</script>"),
		"too big": append(pngBytes(1, 1), make([]byte, MaxBytes)...),
		"broken":  pngBytes(4, 4)[:30],
	} {
		if _, err := s.Upload(ctx, a, bytes.NewReader(data)); !errors.As(err, &ve) {
			t.Errorf("%s: want validation error, got %v", name, err)
		}
	}
}

func TestAvatar(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	us := users.NewService(pool)
	store := fakeStore{}
	s := NewService(pool, store, us)
	a := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	if _, err := s.Avatar(ctx, a, bytes.NewReader(pngBytes(2, 2))); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("no profile yet: %v", err)
	}
	us.Onboard(ctx, a, users.OnboardInput{Handle: "orkan", DisplayName: "O"}) // a reader: no posting rights needed

	// 300x100, blue in the middle third, red at the sides: the square crop keeps only blue.
	wide := image.NewRGBA(image.Rect(0, 0, 300, 100))
	for x := range 300 {
		for y := range 100 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 100 && x < 200 {
				c = color.RGBA{0, 0, 255, 255}
			}
			wide.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	png.Encode(&buf, wide)
	url, err := s.Avatar(ctx, a, &buf)
	if err != nil || !strings.HasPrefix(url, "https://cdn/avatars/"+a.UserID+"/") {
		t.Fatalf("avatar: %q %v", url, err)
	}
	got, err := jpeg.Decode(bytes.NewReader(store[strings.TrimPrefix(url, "https://cdn/")]))
	if err != nil || got.Bounds().Dx() != 256 || got.Bounds().Dy() != 256 {
		t.Fatalf("stored: %v %v", got.Bounds(), err)
	}
	if r, _, b, _ := got.At(2, 128).RGBA(); r > b {
		t.Errorf("crop not centered: left edge is red")
	}
	if u, _ := us.Get(ctx, a.UserID); u.AvatarUrl == nil || *u.AvatarUrl != url {
		t.Fatalf("profile not updated: %+v", u)
	}

	if _, err := s.Avatar(ctx, a, bytes.NewReader(jpegWithEXIF())); err != nil {
		t.Fatalf("jpeg: %v", err)
	}
	for path, b := range store {
		if bytes.Contains(b, []byte("GPSDATA")) {
			t.Errorf("%s kept EXIF", path)
		}
	}
	var ve *apperr.ValidationError
	if _, err := s.Avatar(ctx, a, strings.NewReader("GIF89a not really")); !errors.As(err, &ve) {
		t.Errorf("gif accepted: %v", err)
	}
	if err := us.SetAvatar(ctx, a, nil); err != nil {
		t.Fatal(err)
	}
	if u, _ := us.Get(ctx, a.UserID); u.AvatarUrl != nil {
		t.Errorf("remove: %+v", u.AvatarUrl)
	}
}
