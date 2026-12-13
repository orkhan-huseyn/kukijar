package web

import (
	"context"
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

func TestDeleteKuki(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	cfg := config.Config{AppURL: "http://app", SessionSecret: "k"}
	verifier := auth.NewVerifier(cfg.SessionSecret)
	us := users.NewService(pool)
	h := NewRouter(Deps{Cfg: cfg, Pool: pool, Verifier: verifier, Users: us, Tracks: tracks.NewService(pool, us),
		Posts: posts.NewService(pool, us, markdown.New("")), Follows: follows.NewService(pool),
		Reactions: reactions.NewService(pool, us), Saves: saves.NewService(pool, us)})
	owner := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	other := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000002"}
	us.Onboard(ctx, owner, users.OnboardInput{Handle: "owner", DisplayName: "Owner"})
	us.Onboard(ctx, other, users.OnboardInput{Handle: "other", DisplayName: "Other"})
	for _, sql := range []string{
		`INSERT INTO tracks (id, owner_id, slug, title) VALUES ('t1', $1, 'go', 'Go')`,
		`INSERT INTO posts (id, author_id, track_id, slug, title) VALUES ('K1', $1, 't1', 'channels-k1', 'Channels')`,
		`INSERT INTO chunks (post_id, position, body_md, body_html) SELECT 'K1', 1, 'x', '<p>x</p>' WHERE $1::uuid IS NOT NULL`,
	} {
		if _, err := pool.Exec(ctx, sql, owner.UserID); err != nil {
			t.Fatal(err)
		}
	}

	const csrfCookie = "c"
	token := (&Server{cfg: cfg}).csrfToken(csrfCookie)
	do := func(method, path string, as *auth.Actor) (int, string, string) {
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("X-CSRF-Token", token)
		req.AddCookie(&http.Cookie{Name: cookieCSRF, Value: csrfCookie})
		req.AddCookie(&http.Cookie{Name: cookieAccess, Value: verifier.Issue(*as)})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Body.String(), rec.Header().Get("Location")
	}

	if code, body, _ := do("GET", "/p/channels-k1", owner); code != 200 || !strings.Contains(body, `id="kuki-delete-dlg"`) || !strings.Contains(body, "data-delete-kuki") {
		t.Fatalf("author's kuki page: %d, menu or dialog missing", code)
	}
	if _, body, _ := do("GET", "/p/channels-k1", other); strings.Contains(body, "kuki-delete-dlg") || strings.Contains(body, "Delete kuki") {
		t.Fatal("a reader sees Delete")
	}
	if code, _, _ := do("GET", "/p/K1/delete", other); code != 404 {
		t.Fatalf("reader's confirm page: %d", code)
	}
	if code, body, _ := do("GET", "/p/K1/delete", owner); code != 200 || !strings.Contains(body, "Delete this kuki?") {
		t.Fatalf("confirm page: %d", code)
	}
	if code, _, _ := do("POST", "/p/K1/delete", other); code != 404 {
		t.Fatalf("reader deleted: %d", code)
	}
	code, body, _ := do("POST", "/p/K1/delete", owner)
	if code != 200 || !strings.Contains(body, "Kuki deleted") || !strings.Contains(body, `action="/p/K1/restore"`) || !strings.Contains(body, "“Channels”") {
		t.Fatalf("delete: %d %s", code, body)
	}
	if code, _, _ := do("GET", "/p/channels-k1", owner); code != 404 {
		t.Fatalf("deleted kuki page: %d", code)
	}
	if code, _, loc := do("POST", "/p/K1/restore", owner); code != http.StatusSeeOther || loc != "/p/K1" {
		t.Fatalf("undo: %d %q", code, loc)
	}
	if code, _, _ := do("GET", "/p/channels-k1", other); code != 200 {
		t.Fatalf("restored kuki page: %d", code)
	}
}
