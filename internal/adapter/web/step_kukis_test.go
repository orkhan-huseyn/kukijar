package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oklog/ulid/v2"

	"github.com/orkhan-huseyn/kukijar/internal/feature/clubs"
	"github.com/orkhan-huseyn/kukijar/internal/feature/drafts"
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

func TestKukisOnSteps(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	cfg := config.Config{AppURL: "http://app", SessionSecret: "k"}
	verifier := auth.NewVerifier(cfg.SessionSecret)
	us := users.NewService(pool)
	ps := posts.NewService(pool, us, markdown.New(""))
	rm := roadmaps.NewService(pool, markdown.NewStep())
	ds := drafts.NewService(pool, us, ps)
	h := NewRouter(Deps{Cfg: cfg, Pool: pool, Verifier: verifier, Users: us, Tracks: tracks.NewService(pool, us), Roadmaps: rm,
		Posts: ps, Drafts: ds, Follows: follows.NewService(pool), Reactions: reactions.NewService(pool, us), Saves: saves.NewService(pool, us), Clubs: clubs.NewService(pool, nil)})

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
	for _, sql := range []string{
		`UPDATE users SET probation = false`,
		`INSERT INTO tracks (id, owner_id, slug, title) VALUES ('t1', '` + owner.UserID + `', 'planned', 'Planned'), ('t2', '` + owner.UserID + `', 'unplanned', 'Unplanned'),
			('t3', '` + other.UserID + `', 'theirs', 'Theirs')`,
	} {
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := rm.Save(ctx, owner, "t1", 0, []roadmaps.StepInput{{Title: "First"}, {Title: "Second"}, {Title: "Third"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := rm.Save(ctx, other, "t3", 0, []roadmaps.StepInput{{Title: "Their step"}}); err != nil {
		t.Fatal(err)
	}
	steps, _ := rm.Steps(ctx, "t1")
	if err := rm.SetChecked(ctx, owner, "t1", steps[0].ID, true); err != nil {
		t.Fatal(err)
	}
	get := func(path string) (int, string) {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(&http.Cookie{Name: cookieAccess, Value: verifier.Issue(*owner)})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		b, _ := io.ReadAll(rec.Body)
		return rec.Code, string(b)
	}
	picked := func(name, path, want string) {
		t.Helper()
		code, body := get(path)
		if code != 200 || !strings.Contains(body, `<option value="`+want+`" selected>`) {
			t.Errorf("%s: %d, want %q selected", name, code, want)
		}
	}

	// The default step: current, from the step link, from a draft, none, or the current one when the draft's is gone.
	picked("compose", "/write?track=t1", steps[1].ID)
	picked("step link", "/write?track=t1&step="+steps[2].ID, steps[2].ID)
	picked("picker swap", "/write/steps?track=t1", steps[1].ID)
	_, body := get("/write?track=t1")
	if !strings.Contains(body, "✓ First") || !strings.Contains(body, "No step") {
		t.Error("compose: options")
	}
	for _, d := range []struct{ name, step, want string }{{"draft", steps[2].ID, steps[2].ID}, {"draft, no step", "", ""}, {"draft, step gone", "gone", steps[1].ID}} {
		id := ulid.Make().String()
		c, _ := json.Marshal(posts.Content{V: 1, StepID: d.step, Chunks: []posts.ChunkContent{posts.NewChunk("c1", "", []posts.Block{{Type: "text", MD: "hi"}})}})
		track := "t1"
		if _, _, err := ds.Save(ctx, owner, id, drafts.SaveInput{TrackID: &track, Content: c}); err != nil {
			t.Fatal(err)
		}
		picked(d.name, "/write?draft="+id, d.want)
	}

	// No picker for a track without a roadmap, or for someone else's track.
	for _, path := range []string{"/write?track=t2", "/write/steps?track=t2", "/write/steps?track=t3"} {
		if _, body := get(path); strings.Contains(body, "cmp-step-sel") {
			t.Errorf("%s: has a picker", path)
		}
	}

	// A kuki on a step: the line on its page, its step in Edit, and it shows under the step.
	k, err := ps.Create(ctx, owner, posts.CreateInput{TrackID: "t1", Content: posts.Content{V: 1, StepID: steps[2].ID,
		Chunks: []posts.ChunkContent{posts.NewChunk("c1", "", []posts.Block{{Type: "text", MD: "on the third step"}})}}})
	if err != nil {
		t.Fatal(err)
	}
	_, body = get("/p/" + k.Slug)
	if !strings.Contains(body, `href="/@owner/planned/roadmap#step-3"`) || !strings.Contains(body, `<span class="step-name">Third</span>`) {
		t.Error("kuki page: no step line")
	}
	picked("edit", "/p/"+k.ID+"/edit", steps[2].ID)
	if _, body = get("/@owner/planned/roadmap"); !strings.Contains(body, `href="/p/`+k.Slug+`"`) {
		t.Error("roadmap tab: kuki not under its step")
	}
	plain, _ := ps.Create(ctx, owner, posts.CreateInput{TrackID: "t1", Content: posts.Content{V: 1,
		Chunks: []posts.ChunkContent{posts.NewChunk("c1", "", []posts.Block{{Type: "text", MD: "no step"}})}}})
	if _, body = get("/p/" + plain.Slug); strings.Contains(body, "step-line") {
		t.Error("kuki without a step shows a step line")
	}
	if _, body = get("/@owner/planned"); strings.Contains(body, "step-line") {
		t.Error("track cards show the step line")
	}
}
