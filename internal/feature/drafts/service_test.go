package drafts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"

	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/db/dbtest"
	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
)

func text(s string) json.RawMessage {
	b, _ := json.Marshal(posts.Content{V: 1, Chunks: []posts.ChunkContent{posts.NewChunk("c1", s, nil)}})
	return b
}

func TestDrafts(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	us := users.NewService(pool)
	ts := tracks.NewService(pool, us)
	ps := posts.NewService(pool, us, markdown.New("/media/"))
	s := NewService(pool, us, ps)
	s.after = func(time.Duration, func()) {}

	a := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	b := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000002"}
	for i, x := range []*auth.Actor{a, b} {
		if _, err := us.Onboard(ctx, x, users.OnboardInput{Handle: fmt.Sprintf("user%d", i), DisplayName: "U"}); err != nil {
			t.Fatal(err)
		}
	}
	id := ulid.Make().String()
	if _, _, err := s.Save(ctx, a, id, SaveInput{Content: text("hi")}); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("reader saved a draft: %v", err)
	}
	pool.Exec(ctx, "UPDATE users SET can_post = true, probation = false")
	tr, _ := ts.Create(ctx, a, tracks.CreateInput{Title: "Inference"})

	// Create, save, repeat, conflict.
	rev, _, err := s.Save(ctx, a, id, SaveInput{TrackID: &tr.ID, Content: text("first")})
	if err != nil || rev != 1 {
		t.Fatalf("create: %d %v", rev, err)
	}
	if rev, _, err = s.Save(ctx, a, id, SaveInput{BaseRevision: 1, TrackID: &tr.ID, Content: text("second")}); err != nil || rev != 2 {
		t.Fatalf("save: %d %v", rev, err)
	}
	if rev, _, err = s.Save(ctx, a, id, SaveInput{BaseRevision: 1, TrackID: &tr.ID, Content: text("second")}); err != nil || rev != 2 {
		t.Fatalf("repeated save: %d %v", rev, err)
	}
	if _, _, err = s.Save(ctx, a, id, SaveInput{BaseRevision: 1, TrackID: &tr.ID, Content: text("other device")}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("stale save: %v", err)
	}
	if _, err := s.Get(ctx, b, id); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("someone else's draft: %v", err)
	}
	if _, _, err := s.Save(ctx, b, id, SaveInput{BaseRevision: 2, Content: text("mine now")}); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("someone else saved: %v", err)
	}
	list, _ := s.List(ctx, a)
	if len(list) != 1 || list[0].Title != "second" || list[0].Track != "Inference" || list[0].Chunks != 1 {
		t.Fatalf("list: %+v", list)
	}

	// Trash and undo.
	if err := s.Trash(ctx, a, id); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(ctx, a); len(list) != 0 {
		t.Fatalf("trashed draft listed")
	}
	if err := s.Restore(ctx, a, id); err != nil {
		t.Fatal(err)
	}

	// Discard is for good, also when it arrives before the first save.
	if err := s.Discard(ctx, a, id); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Save(ctx, a, id, SaveInput{BaseRevision: 2, Content: text("late save")}); !errors.Is(err, apperr.ErrGone) {
		t.Fatalf("save after discard: %v", err)
	}
	early := ulid.Make().String()
	if err := s.Discard(ctx, a, early); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Save(ctx, a, early, SaveInput{Content: text("slow first save")}); !errors.Is(err, apperr.ErrGone) {
		t.Fatalf("first save after discard: %v", err)
	}

	// Posting: the wait takes a place, Undo frees it.
	d1 := ulid.Make().String()
	s.Save(ctx, a, d1, SaveInput{TrackID: &tr.ID, Content: text("To post")})
	if _, err := s.Post(ctx, a, d1, 0); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("post with old revision: %v", err)
	}
	p, err := s.Post(ctx, a, d1, 1)
	if err != nil || p.PublishAt.Sub(p.ServerNow) != Wait {
		t.Fatalf("post: %+v %v", p, err)
	}
	if left, _, _ := ps.Allowance(ctx, a); left != 2 {
		t.Fatalf("waiting draft didn't take a place: %d left", left)
	}
	if _, _, err := s.Save(ctx, a, d1, SaveInput{BaseRevision: 1, Content: text("edit while posting")}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("save while posting: %v", err)
	}
	if err := s.Undo(ctx, a, d1); err != nil {
		t.Fatal(err)
	}
	if left, _, _ := ps.Allowance(ctx, a); left != 3 {
		t.Fatalf("undo didn't free the place: %d left", left)
	}
	if n, _ := s.PublishDue(ctx); n != 0 {
		t.Fatalf("published after undo")
	}

	// Post now, the timer and a page load at once: exactly one post.
	s.Post(ctx, a, d1, 1)
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() { defer wg.Done(); s.PostNow(ctx, a, d1); s.PublishDue(ctx) }()
	}
	wg.Wait()
	var n int
	pool.QueryRow(ctx, "SELECT count(*) FROM posts WHERE author_id = $1", a.UserID).Scan(&n)
	if n != 1 {
		t.Fatalf("%d posts from one draft", n)
	}
	var pe *PostedError
	if err := s.Undo(ctx, a, d1); !errors.As(err, &pe) || pe.PostID == "" {
		t.Fatalf("undo after posting: %v", err)
	}
	if left, _, _ := ps.Allowance(ctx, a); left != 2 {
		t.Fatalf("published post not counted once: %d left", left)
	}

	// Two tabs with one place left: only one waits.
	pool.Exec(ctx, "UPDATE users SET probation = true WHERE id = $1", b.UserID)
	tb, _ := ts.Create(ctx, b, tracks.CreateInput{Title: "B"})
	x, y := ulid.Make().String(), ulid.Make().String()
	s.Save(ctx, b, x, SaveInput{TrackID: &tb.ID, Content: text("x")})
	s.Save(ctx, b, y, SaveInput{TrackID: &tb.ID, Content: text("y")})
	errs := make(chan error, 2)
	for _, id := range []string{x, y} {
		go func() { _, err := s.Post(ctx, b, id, 1); errs <- err }()
	}
	e1, e2 := <-errs, <-errs
	if (e1 == nil) == (e2 == nil) || !(errors.Is(e1, apperr.ErrRateLimited) || errors.Is(e2, apperr.ErrRateLimited)) {
		t.Fatalf("two tabs: %v / %v", e1, e2)
	}

	// A draft whose track was deleted can't post; a failed publish goes back to editing with a reason.
	d2 := ulid.Make().String()
	s.Save(ctx, a, d2, SaveInput{TrackID: &tr.ID, Content: text("ok")})
	s.Post(ctx, a, d2, 1)
	pool.Exec(ctx, "UPDATE drafts SET content = $2, publish_at = now() WHERE id = $1", d2, []byte(`{"v":1,"chunks":[{"id":"c1","text_md":" ","attachments":[]}]}`))
	s.PublishDue(ctx)
	if v, _ := s.Get(ctx, a, d2); v.Status != "editing" || v.LastError == "" {
		t.Fatalf("failed publish: %+v", v)
	}
	var ve *apperr.ValidationError
	nt := ulid.Make().String()
	s.Save(ctx, a, nt, SaveInput{Content: text("no track")})
	if _, err := s.Post(ctx, a, nt, 1); !errors.As(err, &ve) {
		t.Fatalf("posted without a track: %v", err)
	}

	// Cleanup: old trash goes, fresh drafts stay.
	s.Trash(ctx, a, nt)
	pool.Exec(ctx, "UPDATE drafts SET deleted_at = now() - interval '25 hours' WHERE id = $1", nt)
	if n, err := s.Cleanup(ctx); err != nil || n != 1 {
		t.Fatalf("cleanup removed %d: %v", n, err)
	}

	// Untouched for a day: only drafts with nothing in them go, in either saved shape.
	kept := map[string]string{
		"blocks text":    `{"v":1,"chunks":[{"id":"c1","blocks":[{"type":"text","md":"hello"}]}]}`,
		"blocks picture": `{"v":1,"chunks":[{"id":"c1","blocks":[{"type":"picture","image_id":"X"}]}]}`,
		"old text":       `{"v":1,"chunks":[{"id":"c1","text_md":"hello","attachments":[]}]}`,
		"old attachment": `{"v":1,"chunks":[{"id":"c1","text_md":"","attachments":[{"id":"a","type":"code"}]}]}`,
	}
	gone := map[string]string{
		"blocks empty": `{"v":1,"chunks":[{"id":"c1","blocks":[{"type":"text","md":"  "}]}]}`,
		"no blocks":    `{"v":1,"chunks":[{"id":"c1","blocks":[]}]}`,
		"old empty":    `{"v":1,"chunks":[{"id":"c1","text_md":" ","attachments":[]}]}`,
	}
	ids := map[string]string{}
	for name, js := range kept {
		ids[name] = ulid.Make().String()
		pool.Exec(ctx, "INSERT INTO drafts (id, author_id, content, updated_at) VALUES ($1, $2, $3, now() - interval '25 hours')", ids[name], a.UserID, []byte(js))
	}
	for name, js := range gone {
		ids[name] = ulid.Make().String()
		pool.Exec(ctx, "INSERT INTO drafts (id, author_id, content, updated_at) VALUES ($1, $2, $3, now() - interval '25 hours')", ids[name], a.UserID, []byte(js))
	}
	s.Cleanup(ctx)
	for name := range kept {
		var n int
		pool.QueryRow(ctx, "SELECT count(*) FROM drafts WHERE id = $1", ids[name]).Scan(&n)
		if n != 1 {
			t.Errorf("cleanup deleted %s", name)
		}
	}
	for name := range gone {
		var n int
		pool.QueryRow(ctx, "SELECT count(*) FROM drafts WHERE id = $1", ids[name]).Scan(&n)
		if n != 0 {
			t.Errorf("cleanup kept %s", name)
		}
	}
}

func TestSummary(t *testing.T) {
	c := posts.Content{Chunks: []posts.ChunkContent{
		posts.NewChunk("", " ", nil),
		posts.NewChunk("", "", []posts.Block{{Type: "picture", ImageID: "X"}}),
		posts.NewChunk("", "- **Bold** start\nsecond", nil),
	}}
	if title, n := summary(c); title != "Picture" || n != 2 {
		t.Fatalf("%q %d", title, n)
	}
}
