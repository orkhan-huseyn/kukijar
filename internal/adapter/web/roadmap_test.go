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
	"github.com/orkhan-huseyn/kukijar/internal/feature/roadmaps"
	"github.com/orkhan-huseyn/kukijar/internal/feature/saves"
	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/config"
	"github.com/orkhan-huseyn/kukijar/internal/platform/db/dbtest"
	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
)

func TestRoadmapTab(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	cfg := config.Config{AppURL: "http://app", SessionSecret: "k"}
	verifier := auth.NewVerifier(cfg.SessionSecret)
	us := users.NewService(pool)
	rm := roadmaps.NewService(pool, markdown.NewStep())
	h := NewRouter(Deps{Cfg: cfg, Pool: pool, Verifier: verifier, Users: us, Tracks: tracks.NewService(pool, us), Roadmaps: rm,
		Posts: posts.NewService(pool, us, markdown.New("")), Follows: follows.NewService(pool),
		Reactions: reactions.NewService(pool, us), Saves: saves.NewService(pool, us)})

	owner := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	if _, err := us.Onboard(ctx, owner, users.OnboardInput{Handle: "owner", DisplayName: "Owner"}); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		`INSERT INTO tracks (id, owner_id, slug, title) VALUES ('t1', $1, 'planned', 'Planned'), ('t2', $1, 'unplanned', 'Unplanned')`,
		`UPDATE users SET probation = true WHERE id = $1`,
	} {
		if _, err := pool.Exec(ctx, sql, owner.UserID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := rm.Save(ctx, owner, "t1", 0, []roadmaps.StepInput{{Title: "Read the paper", BodyMD: "**Read** [it](https://example.com)"}, {Title: "Build it"}}); err != nil {
		t.Fatal(err)
	}
	steps, _ := rm.Steps(ctx, "t1")
	if _, err := pool.Exec(ctx, `WITH p AS (INSERT INTO posts (id, author_id, track_id, slug, step_id) VALUES ('k1', $1, 't1', 'first-k1', $2) RETURNING id)
		INSERT INTO chunks SELECT id, 1, 'x', '<p>My first kuki</p>' FROM p`, owner.UserID, steps[0].ID); err != nil {
		t.Fatal(err)
	}

	get := func(path string, as *auth.Actor) (int, string) {
		req := httptest.NewRequest("GET", path, nil)
		if as != nil {
			req.AddCookie(&http.Cookie{Name: cookieAccess, Value: verifier.Issue(*as)})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		b, _ := io.ReadAll(rec.Body)
		return rec.Code, string(b)
	}
	has := func(name, body string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: missing %q", name, w)
			}
		}
	}
	hasNot := func(name, body string, not ...string) {
		t.Helper()
		for _, n := range not {
			if strings.Contains(body, n) {
				t.Errorf("%s: should not have %q", name, n)
			}
		}
	}

	// Reader with a roadmap: steps, text, kukis, no owner links. The Kukis tab shows the Roadmap tab.
	code, body := get("/@owner/planned/roadmap", nil)
	if code != 200 {
		t.Fatalf("reader roadmap: %d", code)
	}
	has("reader", body, "0 of 2 steps done", "Read the paper", `<strong>Read</strong>`, `href="https://example.com"`,
		"My first kuki", `href="/p/first-k1"`, `🍪</span>1 kuki</span>`, `id="step-1" open`, `href="/@owner/planned/roadmap" aria-current="page"`)
	hasNot("reader", body, "Edit roadmap", "Post a kuki to this step")
	_, body = get("/@owner/planned", nil)
	has("reader kukis tab", body, `href="/@owner/planned/roadmap"`)

	// Reader without a roadmap: no tab, and the tab's URL is a 404.
	_, body = get("/@owner/unplanned", nil)
	hasNot("reader, no roadmap", body, "/roadmap")
	if code, _ = get("/@owner/unplanned/roadmap", nil); code != 404 {
		t.Errorf("reader, no roadmap tab: %d", code)
	}

	// Owner without a roadmap: the tab and its empty state.
	_, body = get("/@owner/unplanned", owner)
	has("owner kukis tab", body, `href="/@owner/unplanned/roadmap"`)
	code, body = get("/@owner/unplanned/roadmap", owner)
	if code != 200 {
		t.Fatalf("owner empty: %d", code)
	}
	has("owner empty", body, "Plan this track as steps", `href="/tracks/t2/roadmap/edit"`)

	// Owner with a roadmap: the edit and post links.
	_, body = get("/@owner/planned/roadmap", owner)
	has("owner", body, "Edit roadmap", "Post a kuki to this step", `href="/write?track=t1&amp;step=`+steps[1].ID+`"`)

	// On probation the owner's tracks aren't indexed, Roadmap tab included.
	has("probation", body, `name="robots" content="noindex`)

	// Only "roadmap" is a third path part.
	if code, _ = get("/@owner/planned/nope", nil); code != 404 {
		t.Errorf("bad third part: %d", code)
	}
}
