package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/clubs"
	"github.com/orkhan-huseyn/kukijar/internal/feature/discover"
	"github.com/orkhan-huseyn/kukijar/internal/feature/feed"
	"github.com/orkhan-huseyn/kukijar/internal/feature/follows"
	"github.com/orkhan-huseyn/kukijar/internal/feature/notifications"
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

func TestClubPages(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	cfg := config.Config{AppURL: "http://app", SessionSecret: "k"}
	verifier := auth.NewVerifier(cfg.SessionSecret)
	us := users.NewService(pool)
	cs := clubs.NewService(pool, nil)
	h := NewRouter(Deps{Cfg: cfg, Pool: pool, Verifier: verifier, Users: us, Tracks: tracks.NewService(pool, us),
		Roadmaps: roadmaps.NewService(pool, markdown.NewStep()), Clubs: cs, Posts: posts.NewService(pool, us, markdown.New("")),
		Follows: follows.NewService(pool), Discover: discover.NewService(pool), Reactions: reactions.NewService(pool, us),
		Saves: saves.NewService(pool, us), Feed: feed.NewService(pool),
		Notifications: notifications.NewService(pool)})

	host := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	reader := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000002"}
	for i, a := range []*auth.Actor{host, reader} {
		if _, err := us.Onboard(ctx, a, users.OnboardInput{Handle: []string{"host", "reader"}[i], DisplayName: "U"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, "UPDATE users SET probation = false, trust = 1.0 WHERE id = $1", host.UserID); err != nil {
		t.Fatal(err)
	}

	const csrfCookie = "c"
	token := (&Server{cfg: cfg}).csrfToken(csrfCookie)
	do := func(method, path string, as *auth.Actor, form url.Values, csrf bool) (int, string, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if csrf {
			req.Header.Set("X-CSRF-Token", token)
			req.AddCookie(&http.Cookie{Name: cookieCSRF, Value: csrfCookie})
		}
		if as != nil {
			req.AddCookie(&http.Cookie{Name: cookieAccess, Value: verifier.Issue(*as)})
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code, rec.Header().Get("Location"), rec.Body.String()
	}

	// Start a read: the form, then a read with two chapters that opened a week ago.
	if code, _, body := do("GET", "/reads/new", host, nil, true); code != 200 || !strings.Contains(body, "You can host") {
		t.Fatalf("start form: %d", code)
	}
	start := url.Values{"book": {"Proofs"}, "question": {"Why?"}, "title": {"One", "", "Two"}, "pace_days": {"7"},
		"starts_on": {clubs.Today().Format("2006-01-02")}, "track_name": {"Reading proofs"}, "topics": {"Logic"}}
	if code, _, _ := do("POST", "/reads", host, start, false); code != 403 {
		t.Errorf("start without CSRF: %d", code)
	}
	// ISBN: a bad one is a field error on the form and a status line in the lookup.
	bad := url.Values{"isbn": {"12-3"}}
	for k, v := range start {
		bad[k] = v
	}
	if code, _, body := do("POST", "/reads", host, bad, true); code != 422 || !strings.Contains(body, "An ISBN has 10 or 13 digits") || !strings.Contains(body, `value="12-3"`) {
		t.Fatalf("bad ISBN: %d", code)
	}
	if code, _, body := do("GET", "/reads/new/isbn/12-3", host, nil, true); code != 200 || !strings.Contains(body, `"status":"An ISBN has 10 or 13 digits."`) {
		t.Fatalf("lookup bad ISBN: %d %s", code, body)
	}
	if code, _, _ := do("GET", "/reads/new/isbn/9781098119065", nil, nil, true); code != 303 && code != 302 {
		t.Fatalf("lookup signed out: %d", code)
	}
	if got := templates.LookupStatus(&clubs.Book{Title: "T", Authors: []string{"A"}}); got != "Found on Open Library: title and authors. It has no cover and no chapters for this book, so add them below." {
		t.Errorf("status: %s", got)
	}
	if got := templates.LookupStatus(&clubs.Book{Title: "T", Authors: []string{"A"}, Chapters: []string{"1"}}); got != "Found on Open Library: title, authors and chapters. It has no cover for this book, so add it below." {
		t.Errorf("status: %s", got)
	}
	if got := templates.LookupStatus(&clubs.Book{Title: "T", Authors: []string{"A"}, CoverURL: "c"}); got != "Found on Open Library: title, authors and cover. It has no chapters for this book, so add them below." {
		t.Errorf("status: %s", got)
	}

	code, loc, _ := do("POST", "/reads", host, start, true)
	if code != 303 || loc != "/reads/proofs" {
		t.Fatalf("start: %d %s", code, loc)
	}
	if code, _, body := do("GET", "/reads/new", host, nil, true); code != 200 || !strings.Contains(body, "You already host a read") {
		t.Errorf("busy host: %d", code)
	}
	// A newcomer sees why, and a send is refused with the reason by the form.
	if code, _, body := do("POST", "/reads", reader, start, true); code != 422 || !strings.Contains(body, "You can’t host yet") || !strings.Contains(body, "Only full members can host.") {
		t.Errorf("newcomer start: %d", code)
	}

	// Reads: open to everyone, and in the tab bar; Saved is not. Saved marks your profile.
	if code, _, body := do("GET", "/reads", nil, nil, false); code != 200 || !strings.Contains(body, "Proofs") {
		t.Errorf("reads signed out: %d", code)
	}
	_, _, body := do("GET", "/reads", reader, nil, true)
	if tabs := body[strings.Index(body, `class="tabbar"`):]; !strings.Contains(tabs, `href="/reads" aria-label="Reads (book clubs)" aria-current="page"`) || strings.Contains(tabs, `href="/saved"`) {
		t.Error("tab bar: no Reads, or Saved is still there")
	}
	_, _, body = do("GET", "/saved", reader, nil, true)
	if tabs := body[strings.Index(body, `class="tabbar"`):]; !strings.Contains(tabs, `href="/@reader" aria-label="Your profile" aria-current="page"`) {
		t.Error("saved: your profile is not marked")
	}
	// The phone Post button is on the five tab screens only, not on pushed ones.
	if !strings.Contains(body, `class="post-fab"`) {
		t.Error("saved: no Post button")
	}
	if _, _, body = do("GET", "/reads/proofs", reader, nil, true); strings.Contains(body, `class="post-fab"`) {
		t.Error("club page: Post button shows")
	}
	// The right column lists what you follow, except on pages with their own cards there.
	if _, _, body = do("GET", "/reads", reader, nil, true); !strings.Contains(body, "Tracks you follow") {
		t.Error("reads: no Tracks you follow")
	}
	if code, _, body := do("GET", "/tracks/new", reader, nil, true); code != 200 || strings.Contains(body, "Tracks you follow") || !strings.Contains(body, "What makes a good track") {
		t.Errorf("new track: %d, right column is not the track tips", code)
	}
	// The feed filters by track with tabs that are links, so they work without JS.
	if _, _, body = do("GET", "/", reader, nil, true); !strings.Contains(body, `role="tablist"`) || !strings.Contains(body, `<a role="tab" href="/" aria-selected="true" aria-current="page">All followed</a>`) {
		t.Error("feed: no track tabs")
	}

	if _, _, body = do("GET", "/", nil, nil, false); !strings.Contains(body, `<a href="/reads">join a book club</a>`) {
		t.Error("signed-out home: no link to the reads")
	}

	// Pages anyone can read, the ones that don’t exist, and the join form, which needs a sign-in.
	for path, want := range map[string]int{"/reads/proofs": 200, "/reads/proofs/1": 200, "/reads/proofs/2": 200,
		"/reads/proofs/3": 404, "/reads/proofs/x": 404, "/reads/nope": 404, "/reads/proofs/join": 303} {
		if code, _, _ := do("GET", path, nil, nil, false); code != want {
			t.Errorf("GET %s: %d, want %d", path, code, want)
		}
	}

	// The join link is the club page with the dialog open, so the form's htmx target is there.
	if code, _, body := do("GET", "/reads/proofs/join", reader, nil, true); code != 200 || !strings.Contains(body, `id="bc-main"`) || !strings.Contains(body, `id="join-dlg" aria-labelledby="jn-h" open data-show`) {
		t.Errorf("join page: %d, no club page with the dialog open", code)
	}

	// A chapter page is open to read, but nobody joins one chapter: the join is on the club page only.
	if code, _, body := do("GET", "/reads/proofs/1", reader, nil, true); code != 200 || strings.Contains(body, "/reads/proofs/join") {
		t.Errorf("chapter page: %d, or it offers a join", code)
	}
	// With no kukis yet, a visitor sees what members do here, and no "No kukis yet" count.
	if _, _, body := do("GET", "/reads/proofs/1", reader, nil, true); !strings.Contains(body, "Members post what they learn here as they read.") || strings.Contains(body, "No kukis yet") {
		t.Error("chapter page: no empty card for a visitor")
	}

	// The reader asks, the host approves. Without CSRF, nothing happens.
	if code, _, _ := do("POST", "/reads/proofs/requests", reader, url.Values{"answer": {"To learn"}, "track_name": {"My proofs"}}, false); code != 403 {
		t.Errorf("request without CSRF: %d", code)
	}
	if code, loc, _ := do("POST", "/reads/proofs/requests", reader, url.Values{"answer": {"To learn"}, "track_name": {"My proofs"}}, true); code != 303 || loc != "/reads/proofs" {
		t.Fatalf("request: %d %s", code, loc)
	}
	if code, _, _ := do("POST", "/reads/proofs/requests/"+reader.UserID+"/approve", reader, nil, true); code != 403 {
		t.Errorf("approve by the reader: %d", code)
	}
	if code, loc, _ := do("POST", "/reads/proofs/requests/"+reader.UserID+"/approve", host, nil, true); code != 303 || !strings.HasPrefix(loc, "/reads/proofs") {
		t.Fatalf("approve: %d %s", code, loc)
	}

	// Each notice names the read and links to it: the host's to the requests tab.
	notes := func(as *auth.Actor, want ...string) {
		t.Helper()
		_, _, body := do("GET", "/notifications", as, nil, true)
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("notifications: no %q", w)
			}
		}
	}
	notes(host, " asked to join <strong>Proofs</strong>", `href="/reads/proofs?tab=requests"`)
	notes(reader, " let you into <strong>Proofs</strong>", `href="/reads/proofs"`)

	// The composer on the club track: only the open chapter, and no "No step".
	var track string
	if err := pool.QueryRow(ctx, "SELECT track_id FROM club_members WHERE user_id = $1", reader.UserID).Scan(&track); err != nil {
		t.Fatal(err)
	}
	_, _, body = do("GET", "/write/steps?track="+track, reader, nil, true)
	if strings.Contains(body, "No step") || !strings.Contains(body, ">One<") || strings.Contains(body, ">Two<") {
		t.Errorf("club steps: %s", body)
	}
	if code, _, body := do("GET", "/write?track="+track, reader, nil, true); code != 200 || strings.Contains(body, "No step") {
		t.Errorf("composer on the club track: %d", code)
	}
	_, _, body = do("GET", "/reads/proofs/1", reader, nil, true)
	if !strings.Contains(body, "Post the first kuki") || !strings.Contains(body, `href="/write?track=`+track) {
		t.Error("chapter 1: no post button for a member")
	}
	if _, err := pool.Exec(ctx, "UPDATE clubs SET starts_on = starts_on - 7"); err != nil {
		t.Fatal(err)
	}
	if _, _, body = do("GET", "/write/steps?track="+track, reader, nil, true); !strings.Contains(body, `selected>Two<`) {
		t.Errorf("a week later: %s", body)
	}
	if _, err := cs.OpenToday(ctx); err != nil {
		t.Fatal(err)
	}
	notes(reader, "Chapter 2 of <strong>Proofs</strong> is open", `href="/reads/proofs/2"`)
	if code, _, _ := do("POST", "/reads/proofs/members/"+reader.UserID+"/remove", host, nil, true); code != 303 {
		t.Fatalf("remove: %d", code)
	}
	notes(reader, " removed you from <strong>Proofs</strong>")
}
