package sharecard

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/db/dbtest"
)

func TestWrap(t *testing.T) {
	f := face(semi, 60)
	lines := wrap(f, strings.Repeat("measure theory ", 40), 1056, 4)
	if len(lines) != 4 || !strings.HasSuffix(lines[3], "…") {
		t.Fatalf("long text: %q", lines)
	}
	for _, l := range lines {
		if measure(f, l) > 1056 {
			t.Errorf("line too wide: %q", l)
		}
	}
	if got := wrap(f, "KV cache 🔥 was eating memory", 1056, 4); len(got) != 1 || strings.Contains(got[0], "🔥") {
		t.Errorf("emoji kept or wrapped: %q", got)
	}
}

type fakeStore struct {
	files map[string][]byte
	puts  int
}

func (f *fakeStore) Get(_ context.Context, path string) ([]byte, error) {
	if b, ok := f.files[path]; ok {
		return b, nil
	}
	return nil, errors.New("not found")
}

func (f *fakeStore) Put(_ context.Context, path, _ string, body io.Reader) (string, error) {
	f.files[path], _ = io.ReadAll(body)
	f.puts++
	return "https://cdn/" + path, nil
}

func TestPNG(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO users (id, handle, display_name, color, avatar_path) VALUES
		('00000000-0000-0000-0000-000000000001', 'orkan', 'Orkan Huseynli', 'teal', 'avatars/o/1.jpg')`)
	exec(`INSERT INTO tracks (id, owner_id, slug, title) VALUES ('t1', '00000000-0000-0000-0000-000000000001', 'inf', 'Learning Inference Engineering')`)
	for i, id := range []string{"p1", "p2"} {
		exec(`INSERT INTO posts (id, author_id, track_id, created_at) VALUES ($1, '00000000-0000-0000-0000-000000000001', 't1', now() - $2 * interval '1 day')`, id, 2-i)
		exec(`INSERT INTO chunks (post_id, position, body_md, body_html) VALUES ($1, 1, 'x', $2)`, id,
			"<p>KV cache was eating my GPU memory. Dropping <code>max_model_len</code> from 32k to 8k freed 11 GB and throughput went up, not down.</p>")
	}
	photo := image.NewRGBA(image.Rect(0, 0, 40, 40))
	var jb bytes.Buffer
	jpeg.Encode(&jb, photo, nil)
	store := &fakeStore{files: map[string][]byte{"avatars/o/1.jpg": jb.Bytes()}}
	s := NewService(pool, store)

	b, err := s.PNG(ctx, "p2")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil || img.Bounds().Dx() != 1200 || img.Bounds().Dy() != 630 {
		t.Fatalf("png: %v %v", img.Bounds(), err)
	}
	if got := color.RGBAModel.Convert(img.At(5, 5)); got != colors["teal"][0] {
		t.Errorf("background %v, want the author's teal", got)
	}
	white := 0
	for x := 72; x < 1128; x++ {
		if r, g, b, _ := img.At(x, 195).RGBA(); r > 0xf000 && g > 0xf000 && b > 0xf000 {
			white++
		}
	}
	if white < 20 {
		t.Errorf("no white text on the first body line")
	}
	if dir := os.Getenv("SHARECARD_OUT"); dir != "" {
		os.WriteFile(dir+"/card.png", b, 0o644)
	}

	if _, err := s.PNG(ctx, "p2"); err != nil || store.puts != 1 {
		t.Errorf("second request redrew the card: %d puts, %v", store.puts, err)
	}
	exec(`UPDATE users SET color = 'orange', profile_updated_at = now() + interval '1 second'`)
	if _, err := s.PNG(ctx, "p2"); err != nil || store.puts != 2 {
		t.Errorf("profile change kept the old card: %d puts", store.puts)
	}
	if _, err := s.PNG(ctx, "nope"); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("missing post: %v", err)
	}
}
