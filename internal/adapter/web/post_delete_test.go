package web

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukijar/internal/feature/follows"
	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/reactions"
	"github.com/orkhan-huseyn/kukijar/internal/feature/saves"
	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/config"
	"github.com/orkhan-huseyn/kukijar/internal/platform/db/dbtest"
	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
)

// Only the author sees Delete; deleting, the Undo page and Undo itself are plain forms and links.
func TestDeleteKuki(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	cfg := config.Config{AppURL: "http://app", SessionSecret: "k"}
	verifier := auth.NewVerifier(cfg.SessionSecret)
	us := users.NewService(pool)
	ps := posts.NewService(pool, us, markdown.New(""))
	h := NewRouter(Deps{Cfg: cfg, Pool: pool, Verifier: verifier, Users: us, Tracks: tracks.NewService(pool, us), Posts: ps,
		Follows: follows.NewService(pool), Reactions: reactions.NewService(pool, us), Saves: saves.NewService(pool, us)})

	owner := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	other := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000002"}
	for _, a := range []struct {
		actor  *auth.Actor
		handle string
	}{{owner, "owner"}, {other, "other"}} {
		if _, err := us.Onboard(ctx, a.actor, users.OnboardInput{Handle: a.handle, DisplayName: a.handle}); err != nil {
			t.Fatal(err)
		}
	}
	pool.Exec(ctx, `UPDATE users SET can_post = true, probation = false`)
	pool.Exec(ctx, `INSERT INTO tracks (id, owner_id, slug, title) VALUES ('t1', $1, 'inference', 'Inference')`, owner.UserID)
	p, err := ps.Create(ctx, owner, posts.CreateInput{TrackID: "t1", Content: posts.Content{Title: "Paged attention",
		Chunks: []posts.ChunkContent{posts.NewChunk("", "KV cache", nil)}}})
	if err != nil {
		t.Fatal(err)
	}

	const csrfCookie = "c"
	token := (&Server{cfg: cfg}).csrfToken(csrfCookie)
	do := func(method, path string, as *auth.Actor) (*httptest.ResponseRecorder, string) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-CSRF-Token", token)
		req.AddCookie(&http.Cookie{Name: cookieCSRF, Value: csrfCookie})
		req.AddCookie(&http.Cookie{Name: cookieAccess, Value: verifier.Issue(*as)})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		b, _ := io.ReadAll(rec.Body)
		return rec, string(b)
	}
	kuki := "/p/" + p.Slug

	if rec, body := do("GET", kuki, owner); rec.Code != 200 || !strings.Contains(body, `command="show-modal"`) || !strings.Contains(body, `id="delete-kuki"`) {
		t.Fatalf("author's page: %d, menu or dialog missing", rec.Code)
	}
	if _, body := do("GET", kuki, other); strings.Contains(body, `command="show-modal"`) || strings.Contains(body, `id="delete-kuki"`) {
		t.Fatal("a reader sees Delete")
	}
	if rec, _ := do("POST", "/p/"+p.ID+"/delete", other); rec.Code != 403 {
		t.Fatalf("reader deleted: %d", rec.Code)
	}

	rec, _ := do("POST", "/p/"+p.ID+"/delete", owner)
	if deleted := "/p/" + p.ID + "/deleted"; rec.Code != 303 || rec.Header().Get("Location") != deleted {
		t.Fatalf("delete: %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec, _ := do("GET", kuki, other); rec.Code != 404 {
		t.Fatalf("deleted kuki: %d", rec.Code)
	}
	if rec, _ := do("GET", "/p/"+p.ID+"/deleted", other); rec.Code != 404 {
		t.Fatalf("reader's Undo page: %d", rec.Code)
	}
	rec, body := do("GET", "/p/"+p.ID+"/deleted", owner)
	if rec.Code != 200 || !strings.Contains(body, "Kuki deleted") || !strings.Contains(body, "“Paged attention” is gone") || !strings.Contains(body, `href="/@owner/inference"`) {
		t.Fatalf("Undo page: %d", rec.Code)
	}

	if rec, _ := do("POST", "/p/"+p.ID+"/restore", other); rec.Code != 404 {
		t.Fatalf("reader restored: %d", rec.Code)
	}
	if rec, _ := do("POST", "/p/"+p.ID+"/restore", owner); rec.Code != 303 || rec.Header().Get("Location") != kuki {
		t.Fatalf("restore: %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec, _ := do("GET", kuki, other); rec.Code != 200 {
		t.Fatalf("restored kuki: %d", rec.Code)
	}
}
