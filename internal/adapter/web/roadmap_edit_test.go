package web

import (
	"cmp"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukijar/internal/feature/follows"
	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/roadmaps"
	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/config"
	"github.com/orkhan-huseyn/kukijar/internal/platform/db/dbtest"
	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
)

func TestApplyAction(t *testing.T) {
	abc := func() []roadmaps.StepInput { return []roadmaps.StepInput{{Title: "a"}, {Title: "b"}, {Title: "c"}} }
	cases := []struct {
		action string
		want   string
		open   int
	}{
		{"add", "a b c -", 3},
		{"del:1", "a c", -1},
		{"del:9", "a b c", -1},
		{"up:1", "b a c", 0},
		{"up:0", "a b c", -1},
		{"down:1", "a c b", 2},
		{"down:2", "a b c", -1},
		{"down:x", "a b c", -1},
		{"", "a b c", -1},
	}
	for _, c := range cases {
		steps := abc()
		open := applyAction(&steps, c.action)
		var got []string
		for _, s := range steps {
			got = append(got, cmp.Or(s.Title, "-"))
		}
		if strings.Join(got, " ") != c.want || open != c.open {
			t.Errorf("%q: got %v open %d, want %s open %d", c.action, got, open, c.want, c.open)
		}
	}

	// The last row can't go: it's replaced with an empty one. Add stops at the limit.
	one := []roadmaps.StepInput{{Title: "a"}}
	if applyAction(&one, "del:0"); len(one) != 1 || one[0].Title != "" {
		t.Errorf("del last: %v", one)
	}
	full := make([]roadmaps.StepInput, roadmaps.MaxSteps)
	if applyAction(&full, "add"); len(full) != roadmaps.MaxSteps {
		t.Errorf("add past the limit: %d", len(full))
	}
}

func TestRoadmapEditor(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	cfg := config.Config{AppURL: "http://app", SessionSecret: "k"}
	verifier := auth.NewVerifier(cfg.SessionSecret)
	us := users.NewService(pool)
	rm := roadmaps.NewService(pool, markdown.NewStep())
	h := NewRouter(Deps{Cfg: cfg, Pool: pool, Verifier: verifier, Users: us, Tracks: tracks.NewService(pool, us), Roadmaps: rm,
		Posts: posts.NewService(pool, us, markdown.New("")), Follows: follows.NewService(pool)})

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
	if _, err := pool.Exec(ctx, `INSERT INTO tracks (id, owner_id, slug, title) VALUES ('t1', $1, 'planned', 'Planned')`, owner.UserID); err != nil {
		t.Fatal(err)
	}

	const csrfCookie = "c"
	token := (&Server{cfg: cfg}).csrfToken(csrfCookie)
	do := func(method, path string, as *auth.Actor, form url.Values) (*httptest.ResponseRecorder, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-CSRF-Token", token)
		req.AddCookie(&http.Cookie{Name: cookieCSRF, Value: csrfCookie})
		if as != nil {
			req.AddCookie(&http.Cookie{Name: cookieAccess, Value: verifier.Issue(*as)})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		b, _ := io.ReadAll(rec.Body)
		return rec, string(b)
	}
	rows := func(version string, steps ...[3]string) url.Values {
		f := url.Values{"version": {version}, "action": {"save"}}
		for _, s := range steps {
			f.Add("id", s[0])
			f.Add("title", s[1])
			f.Add("body", s[2])
		}
		return f
	}

	// Only the owner reaches the editor.
	for _, as := range []*auth.Actor{other} {
		if rec, _ := do("GET", "/tracks/t1/roadmap/edit", as, nil); rec.Code != 404 {
			t.Errorf("non-owner editor: %d", rec.Code)
		}
		if rec, _ := do("POST", "/tracks/t1/roadmap/edit", as, rows("0", [3]string{"", "x", ""})); rec.Code != 404 {
			t.Errorf("non-owner save: %d", rec.Code)
		}
		if rec, _ := do("POST", "/tracks/t1/roadmap/delete", as, url.Values{}); rec.Code != 404 {
			t.Errorf("non-owner delete: %d", rec.Code)
		}
	}

	// A new roadmap: two empty rows and "Create roadmap".
	rec, body := do("GET", "/tracks/t1/roadmap/edit", owner, nil)
	if rec.Code != 200 || strings.Count(body, `name="title"`) != 3 || !strings.Contains(body, "Create roadmap") { // 2 rows + the JS template row
		t.Fatalf("new editor: %d, %d rows", rec.Code, strings.Count(body, `name="title"`))
	}

	// A step with text but no title: 422, the typed values kept, the error by the field.
	rec, body = do("POST", "/tracks/t1/roadmap/edit", owner, rows("0", [3]string{"", "First", ""}, [3]string{"", "", "orphan text"}))
	if rec.Code != 422 || !strings.Contains(body, `value="First"`) || !strings.Contains(body, "orphan text") || !strings.Contains(body, "Give this step a title") {
		t.Errorf("invalid save: %d", rec.Code)
	}

	// Save: to the Roadmap tab.
	rec, _ = do("POST", "/tracks/t1/roadmap/edit", owner, rows("0", [3]string{"", "First", "Read **this**"}, [3]string{"", "Second", ""}))
	if rec.Code != 303 || rec.Header().Get("Location") != "/@owner/planned/roadmap" {
		t.Fatalf("save: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	r, _ := rm.Get(ctx, "t1")
	if len(r.Steps) != 2 || r.Steps[0].Title != "First" {
		t.Fatalf("saved steps: %+v", r.Steps)
	}
	_, body = do("GET", "/tracks/t1/roadmap/edit", owner, nil)
	if !strings.Contains(body, "Edit roadmap") || !strings.Contains(body, `value="`+r.Steps[1].ID+`"`) {
		t.Error("edit form: missing the saved rows")
	}

	// A stale version: the conflict text, with the typed values.
	rec, body = do("POST", "/tracks/t1/roadmap/edit", owner, rows("0", [3]string{"", "Mine", ""}))
	if rec.Code != 409 || !strings.Contains(body, "This roadmap changed elsewhere. Reload to see it.") || !strings.Contains(body, `value="Mine"`) {
		t.Errorf("conflict: %d", rec.Code)
	}

	// A no-JS row button re-renders without saving.
	f := rows(strconv.Itoa(r.Version), [3]string{r.Steps[0].ID, "First", ""}, [3]string{r.Steps[1].ID, "Second", ""})
	f.Set("action", "up:1")
	rec, body = do("POST", "/tracks/t1/roadmap/edit", owner, f)
	if rec.Code != 200 || strings.Index(body, `value="Second"`) > strings.Index(body, `value="First"`) {
		t.Errorf("move up: %d", rec.Code)
	}
	if v, _ := rm.Get(ctx, "t1"); v.Version != r.Version {
		t.Errorf("a row button saved: version %d", v.Version)
	}

	// Checks: only the owner, only steps of this track.
	check := func(as *auth.Actor, step, on string, htmx bool) (*httptest.ResponseRecorder, string) {
		req := httptest.NewRequest("POST", "/tracks/t1/roadmap/steps/"+step+"/check", strings.NewReader(url.Values{"on": {on}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("X-CSRF-Token", token)
		req.AddCookie(&http.Cookie{Name: cookieCSRF, Value: csrfCookie})
		req.AddCookie(&http.Cookie{Name: cookieAccess, Value: verifier.Issue(*as)})
		if htmx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec, rec.Body.String()
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tracks (id, owner_id, slug, title) VALUES ('t2', $1, 'other', 'Other')`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err := rm.Save(ctx, owner, "t2", 0, []roadmaps.StepInput{{Title: "Elsewhere"}}); err != nil {
		t.Fatal(err)
	}
	r2, _ := rm.Get(ctx, "t2")
	if rec, _ := check(other, r.Steps[0].ID, "1", true); rec.Code != 404 {
		t.Errorf("non-owner check: %d", rec.Code)
	}
	if rec, _ := check(owner, r2.Steps[0].ID, "1", true); rec.Code != 404 {
		t.Errorf("step of another track: %d", rec.Code)
	}

	// Out of order: step 2 first. htmx gets the list back, the current step still step 1.
	rec, body = check(owner, r.Steps[1].ID, "1", true)
	if rec.Code != 200 || !strings.Contains(body, `id="roadmap"`) || !strings.Contains(body, "1 of 2 steps done") ||
		!strings.Contains(body, `id="step-1" open`) || strings.Contains(body, "<html") {
		t.Errorf("check step 2: %d %s", rec.Code, body)
	}
	// Without JS: back to the step. Then step 2 unchecked: the current step moves to it.
	rec, _ = check(owner, r.Steps[0].ID, "1", false)
	if rec.Code != 303 || rec.Header().Get("Location") != "/@owner/planned/roadmap#step-1" {
		t.Errorf("no-JS check: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	rec, body = check(owner, r.Steps[1].ID, "", true)
	if rec.Code != 200 || !strings.Contains(body, "1 of 2 steps done") || !strings.Contains(body, `id="step-2" open`) {
		t.Errorf("uncheck step 2: %d", rec.Code)
	}
	var status string
	var notes, items int
	pool.QueryRow(ctx, `SELECT status FROM tracks WHERE id = 't1'`).Scan(&status)
	pool.QueryRow(ctx, `SELECT count(*) FROM notifications`).Scan(&notes)
	pool.QueryRow(ctx, `SELECT count(*) FROM posts`).Scan(&items)
	if status != "active" || notes != 0 || items != 0 {
		t.Errorf("checks touched more: status %s, %d notifications, %d posts", status, notes, items)
	}

	// Delete: the confirm page, then the roadmap goes and its kukis stay.
	if _, err := pool.Exec(ctx, `INSERT INTO posts (id, author_id, track_id, slug, step_id) VALUES ('k1', $1, 't1', 'k1', $2)`, owner.UserID, r.Steps[0].ID); err != nil {
		t.Fatal(err)
	}
	rec, body = do("GET", "/tracks/t1/roadmap/delete", owner, nil)
	if rec.Code != 200 || !strings.Contains(body, "Delete this roadmap?") || !strings.Contains(body, "Your kuki stays in the track") {
		t.Errorf("delete confirm: %d", rec.Code)
	}
	rec, _ = do("POST", "/tracks/t1/roadmap/delete", owner, url.Values{})
	if rec.Code != 303 || rec.Header().Get("Location") != "/@owner/planned/roadmap" {
		t.Errorf("delete: %d", rec.Code)
	}
	var kukis []string
	rs, _ := pool.Query(ctx, `SELECT id FROM posts WHERE track_id = 't1' AND step_id IS NULL`)
	for rs.Next() {
		var id string
		rs.Scan(&id)
		kukis = append(kukis, id)
	}
	if !slices.Equal(kukis, []string{"k1"}) {
		t.Errorf("kukis after delete: %v", kukis)
	}
}
