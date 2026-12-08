package posts

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/db/dbtest"
	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
)

func TestPosts(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	us := users.NewService(pool)
	ts := tracks.NewService(pool, us)
	s := NewService(pool, us, markdown.New(""))

	a := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	b := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000002"}
	for i, x := range []*auth.Actor{a, b} {
		if _, err := us.Onboard(ctx, x, users.OnboardInput{Handle: fmt.Sprintf("user%d", i), DisplayName: "U"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Create(ctx, a, CreateInput{Content: md("hi")}); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("reader posted: %v", err)
	}
	pool.Exec(ctx, "UPDATE users SET can_post = true, probation = false")
	tr, _ := ts.Create(ctx, a, tracks.CreateInput{Title: "Inference"})
	other, _ := ts.Create(ctx, b, tracks.CreateInput{Title: "Theirs"})

	var ve *apperr.ValidationError
	bad := []CreateInput{
		{TrackID: tr.ID, Content: md(" ", "")},
		{TrackID: tr.ID, Content: md(strings.Split(strings.Repeat("x,", 11), ",")...)},
		{TrackID: tr.ID, Content: md(strings.Repeat("é", 1001))},
		{TrackID: other.ID, Content: md("not my track")},
	}
	for _, in := range bad {
		if _, err := s.Create(ctx, a, in); !errors.As(err, &ve) {
			t.Errorf("%d chunks: want validation error, got %v", len(in.Content.Chunks), err)
		}
	}

	var ids []string
	for i := 1; i <= 3; i++ {
		p, err := s.Create(ctx, a, CreateInput{TrackID: tr.ID, Content: md(fmt.Sprintf("Post **%d**", i), "", "second chunk")})
		if err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf("post-%d-%s", i, strings.ToLower(p.ID[20:])); p.Slug != want {
			t.Fatalf("slug %q, want %q", p.Slug, want)
		}
		ids = append(ids, p.ID)
	}
	if _, err := s.Create(ctx, a, CreateInput{TrackID: tr.ID, Content: md("4th")}); !errors.Is(err, apperr.ErrRateLimited) {
		t.Fatalf("4th post in a day: %v", err)
	}
	if left, limit, _ := s.Allowance(ctx, a); left != 0 || limit != 3 {
		t.Fatalf("allowance %d of %d", left, limit)
	}
	// posts from before the viewer's midnight no longer count
	shift := (time.Since(dayStart(ctx, time.Now())) + time.Minute).String()
	pool.Exec(ctx, "UPDATE posts SET created_at = created_at - $1::interval WHERE author_id = $2", shift, a.UserID)
	if left, _, _ := s.Allowance(ctx, a); left != 3 {
		t.Fatalf("allowance after midnight %d", left)
	}
	pool.Exec(ctx, "UPDATE posts SET created_at = created_at + $1::interval WHERE author_id = $2", shift, a.UserID)
	if got := dayStart(WithZone(ctx, ZoneOf("Asia/Baku")), time.Date(2026, 1, 1, 21, 0, 0, 0, time.UTC)); !got.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, ZoneOf("Asia/Baku"))) {
		t.Fatalf("Baku day starts %v", got)
	}
	pool.Exec(ctx, "UPDATE users SET probation = true WHERE id = $1", b.UserID)
	if left, limit, _ := s.Allowance(ctx, b); left != 1 || limit != 1 {
		t.Fatalf("probation allowance %d of %d", left, limit)
	}

	bySlug, err := s.Get(ctx, "post-2-"+strings.ToLower(ids[1][20:]))
	if err != nil || bySlug.Post.ID != ids[1] {
		t.Fatalf("by slug: %v", err)
	}
	th, err := s.Get(ctx, ids[1])
	if err != nil || th.Number != 2 || len(th.Chunks) != 2 || th.Chunks[0].BodyHtml != "<p>Post <strong>2</strong></p>\n" {
		t.Fatalf("thread: %+v %v", th, err)
	}
	if th.Prev == nil || th.Prev.ID != ids[0] || th.Prev.Excerpt != "Post 1" || th.Next == nil || th.Next.ID != ids[2] {
		t.Fatalf("neighbors: %+v %+v", th.Prev, th.Next)
	}
	if th.Total != 3 {
		t.Fatalf("total %d", th.Total)
	}
	feed, err := s.Feed(ctx, tr.ID)
	if err != nil || len(feed) != 3 || feed[0].ID != ids[2] ||
		feed[0].BodyHtml != "<p>Post <strong>3</strong></p>\n\n<p>second chunk</p>\n" {
		t.Fatalf("feed: %+v %v", feed, err)
	}
	if _, err := s.Get(ctx, "nope"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("missing post: %v", err)
	}

	// Pagination: add older posts directly, then walk the pages.
	for i := 0; i < 25; i++ {
		pool.Exec(ctx, `WITH p AS (INSERT INTO posts (id, author_id, track_id, created_at)
			VALUES ($1, $2, $3, now() - make_interval(days => $4)) RETURNING id)
			INSERT INTO chunks SELECT id, 1, 'old', '<p>old</p>' FROM p`, fmt.Sprintf("old%02d", i), a.UserID, tr.ID, i+1)
	}
	seen, cursor := 0, ""
	for page := 0; page < 5; page++ {
		cards, next, err := s.ByTrack(ctx, tr.ID, cursor)
		if err != nil {
			t.Fatal(err)
		}
		seen += len(cards)
		if cursor = next; cursor == "" {
			break
		}
	}
	if seen != 28 {
		t.Fatalf("paged through %d posts, want 28", seen)
	}
}

func TestUpdateAndImageCap(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	us := users.NewService(pool)
	ts := tracks.NewService(pool, us)
	s := NewService(pool, us, markdown.New("/media/"))
	a := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	b := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000002"}
	us.Onboard(ctx, a, users.OnboardInput{Handle: "aaa", DisplayName: "A"})
	us.Onboard(ctx, b, users.OnboardInput{Handle: "bbb", DisplayName: "B"})
	pool.Exec(ctx, "UPDATE users SET can_post = true, probation = false")
	tr, _ := ts.Create(ctx, a, tracks.CreateInput{Title: "T"})

	pic := func(n int) []Block {
		var out []Block
		for i := range n {
			id := fmt.Sprintf("IMG%d", i)
			pool.Exec(ctx, "INSERT INTO post_images (id, owner_id, storage_path, width, height) VALUES ($1, $2, $3, 1, 1) ON CONFLICT DO NOTHING",
				id, a.UserID, a.UserID+"/"+id+".png")
			out = append(out, Block{ID: id, Type: "picture", ImageID: id, Alt: "a photo"})
		}
		return out
	}
	five := Content{Chunks: []ChunkContent{NewChunk("", "x", pic(3)), NewChunk("", "", pic(5)[3:])}}
	var ve *apperr.ValidationError
	if _, err := s.Create(ctx, a, CreateInput{TrackID: tr.ID, Content: five}); !errors.As(err, &ve) {
		t.Fatalf("5 images accepted: %v", err)
	}
	theirs := Content{Chunks: []ChunkContent{NewChunk("", "", []Block{{Type: "picture", ImageID: "NOTMINE"}})}}
	if _, err := s.Create(ctx, a, CreateInput{TrackID: tr.ID, Content: theirs}); !errors.As(err, &ve) {
		t.Fatalf("unknown image accepted: %v", err)
	}
	// 1,000 characters plus picture descriptions and formatting is still within the limit.
	four := Content{Chunks: []ChunkContent{NewChunk("", "**"+strings.Repeat("x", 1000)+"**", pic(4))}}
	p, err := s.Create(ctx, a, CreateInput{TrackID: tr.ID, Content: four})
	id := p.ID
	if err != nil {
		t.Fatalf("4 images: %v", err)
	}
	var attached int
	pool.QueryRow(ctx, "SELECT count(*) FROM post_images WHERE post_id = $1", id).Scan(&attached)
	if attached != 4 {
		t.Fatalf("%d pictures attached to the post", attached)
	}

	if _, err := s.Update(ctx, b, id, md("hijack")); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("other user edited: %v", err)
	}
	if _, err := s.Update(ctx, a, "nope", md("x")); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("missing post: %v", err)
	}
	if reopened, err := s.Update(ctx, a, id, md("Fixed **typo**", "", "new chunk")); err != nil || reopened {
		t.Fatal(err)
	}
	th, _ := s.Get(ctx, id)
	if len(th.Chunks) != 2 || th.Chunks[0].BodyHtml != "<p>Fixed <strong>typo</strong></p>\n" || !th.Post.UpdatedAt.After(th.Post.CreatedAt) {
		t.Fatalf("after update: %+v", th)
	}
	if left, _, _ := s.Allowance(ctx, a); left != 2 {
		t.Fatalf("edit counted against the limit: %d left", left)
	}

	// Editing a folded kuki reopens it and drops its Slop; other reactions stay.
	pool.Exec(ctx, "UPDATE posts SET folded = true WHERE id = $1", id)
	pool.Exec(ctx, `INSERT INTO reactions (user_id, post_id, kind, slop_reason, weight) VALUES ($1, $2, 'slop', 'just filler', 1)`, b.UserID, id)
	if reopened, err := s.Update(ctx, a, id, md("Now with my own code")); err != nil || !reopened {
		t.Fatalf("reopened %v: %v", reopened, err)
	}
	var folded bool
	var slops int
	pool.QueryRow(ctx, `SELECT folded, (SELECT count(*) FROM reactions WHERE post_id = $1) FROM posts WHERE id = $1`, id).Scan(&folded, &slops)
	if folded || slops != 0 {
		t.Fatalf("after reopening: folded %v, %d slop", folded, slops)
	}
}

func md(chunks ...string) Content {
	c := Content{V: 1}
	for _, t := range chunks {
		c.Chunks = append(c.Chunks, NewChunk("", t, nil))
	}
	return c
}

func TestRepairOrder(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	us := users.NewService(pool)
	ts := tracks.NewService(pool, us)
	s := NewService(pool, us, markdown.New("/media/"))
	a := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	us.Onboard(ctx, a, users.OnboardInput{Handle: "aaa", DisplayName: "A"})
	pool.Exec(ctx, "UPDATE users SET can_post = true, probation = false")
	tr, _ := ts.Create(ctx, a, tracks.CreateInput{Title: "T"})
	p, err := s.Create(ctx, a, CreateInput{TrackID: tr.ID, Content: md("one", "two", "three")})
	if err != nil {
		t.Fatal(err)
	}
	set := func(pos int, body string, content string) {
		h, _ := s.md.Render(body)
		pool.Exec(ctx, "UPDATE chunks SET body_md = $3, body_html = $4, content = $5 WHERE post_id = $1 AND position = $2", p.ID, pos, body, h, []byte(content))
	}
	// 1. Written as Markdown before the editor, then backfilled with the code moved after the text.
	vllm := "To see an example, I ran a model:\n\n```bash\nvllm serve facebook/opt-125m\n```\n\nSending a request gives the logprobs:\n\n```bash\ncurl http://localhost:8000/v1/completions\n```"
	set(1, vllm, `{"id":"c1","text_md":"To see an example, I ran a model:\n\nSending a request gives the logprobs:","attachments":[{"id":"c1a1","type":"code","lang":"bash","text":"vllm serve facebook/opt-125m"},{"id":"c1a2","type":"code","lang":"bash","text":"curl http://localhost:8000/v1/completions"}]}`)
	// 2. Written in the editor: its content already renders what readers see, so it's kept as it is.
	pool.Exec(ctx, "INSERT INTO post_images (id, owner_id, storage_path, width, height) VALUES ('IMG1', $1, $2, 1, 1)", a.UserID, a.UserID+"/IMG1.png")
	editor := `{"id":"c2","text_md":"A **picture**:","attachments":[{"id":"x1","type":"picture","image_id":"IMG1","alt":"a cat"},{"id":"x2","type":"code","lang":"go","lang_auto":true,"text":"x := 1"},{"id":"x3","type":"code","text":""}]}`
	set(2, "A **picture**:\n\n![a cat](/media/"+a.UserID+"/IMG1.png)\n\n```go\nx := 1\n```", editor)
	// 3. Already blocks: not touched.
	blocks := `{"id": "c3", "blocks": [{"md": "three", "type": "text"}]}`
	set(3, "three", blocks)

	var before []string
	rows, _ := pool.Query(ctx, "SELECT body_md || body_html FROM chunks WHERE post_id = $1 ORDER BY position", p.ID)
	for rows.Next() {
		var x string
		rows.Scan(&x)
		before = append(before, x)
	}

	n, fixed, err := s.RepairOrder(ctx)
	if err != nil || n != 2 || fixed != 1 {
		t.Fatalf("repaired %d, rebuilt %d: %v", n, fixed, err)
	}
	th, _ := s.Get(ctx, p.ID)
	c := ContentOf(th.Chunks)
	var order []string
	for _, b := range c.Chunks[0].Blocks {
		order = append(order, b.Type+":"+b.MD+b.Text)
	}
	if got := strings.Join(order, "|"); got != "text:To see an example, I ran a model:|code:vllm serve facebook/opt-125m|text:Sending a request gives the logprobs:|code:curl http://localhost:8000/v1/completions" {
		t.Errorf("markdown-era chunk: %s", got)
	}
	want := NewChunk("c2", "A **picture**:", []Block{{ID: "x1", Type: "picture", ImageID: "IMG1", Alt: "a cat"}, {ID: "x2", Type: "code", Lang: "go", LangAuto: true, Text: "x := 1"}, {ID: "x3", Type: "code"}})
	if !reflect.DeepEqual(c.Chunks[1], want) {
		t.Errorf("editor chunk changed:\n%+v\nwant\n%+v", c.Chunks[1], want)
	}
	if string(th.Chunks[2].Content) != blocks {
		t.Errorf("blocks chunk rewritten: %s", th.Chunks[2].Content)
	}
	for i, ch := range th.Chunks {
		if ch.BodyMd+ch.BodyHtml != before[i] {
			t.Errorf("chunk %d: what readers see changed", i+1)
		}
	}
	// The rebuilt chunk posts back exactly what readers saw.
	if got := toMarkdown(c.Chunks[0], nil); got != vllm {
		t.Errorf("rebuilt chunk as Markdown:\n%s", got)
	}
	if n, _, _ := s.RepairOrder(ctx); n != 0 {
		t.Errorf("second run rewrote %d", n)
	}
}

func TestRepairBreaks(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	us := users.NewService(pool)
	ts := tracks.NewService(pool, us)
	s := NewService(pool, us, markdown.New("/media/"))
	a := &auth.Actor{UserID: "00000000-0000-0000-0000-000000000001"}
	us.Onboard(ctx, a, users.OnboardInput{Handle: "aaa", DisplayName: "A"})
	pool.Exec(ctx, "UPDATE users SET can_post = true, probation = false")
	tr, _ := ts.Create(ctx, a, tracks.CreateInput{Title: "T"})
	p, err := s.Create(ctx, a, CreateInput{TrackID: tr.ID, Content: md("one", "two")})
	if err != nil {
		t.Fatal(err)
	}
	pic := "![a cat](/media/" + a.UserID + "/IMG1.png)"
	set := func(pos int, text string, rest ...string) {
		body := strings.Join(append([]string{text}, rest...), "\n\n")
		h, _ := s.md.Render(body)
		c := NewChunk(fmt.Sprintf("c%d", pos), text, nil)
		if len(rest) > 0 {
			c.Blocks = append(c.Blocks, Block{ID: "p", Type: "picture", ImageID: "IMG1", Alt: "a cat"})
		}
		js, _ := json.Marshal(c)
		pool.Exec(ctx, "UPDATE chunks SET body_md = $3, body_html = $4, content = $5 WHERE post_id = $1 AND position = $2", p.ID, pos, body, h, js)
	}
	set(1, "Look:\n\n- Husserl - _Phenomenology_\\\n- Clark \\& Chalmers\\", pic)
	set(2, "a real\\\nbreak")

	n, err := s.RepairBreaks(ctx)
	if err != nil || n != 1 {
		t.Fatalf("repaired %d: %v", n, err)
	}
	th, _ := s.Get(ctx, p.ID)
	if got := th.Chunks[0].BodyMd; got != "Look:\n\n- Husserl - _Phenomenology_\n- Clark \\& Chalmers\n\n"+pic {
		t.Errorf("body_md: %q", got)
	}
	if h := th.Chunks[0].BodyHtml; strings.Contains(h, "\\") || !strings.Contains(h, "<img") {
		t.Errorf("body_html: %s", h)
	}
	if !strings.Contains(string(th.Chunks[0].Content), `_Phenomenology_\n- Clark \\& Chalmers"`) {
		t.Errorf("content: %s", th.Chunks[0].Content)
	}
	if !strings.Contains(th.Chunks[1].BodyHtml, "<br>") {
		t.Errorf("a real break was removed: %s", th.Chunks[1].BodyHtml)
	}
	if n, _ := s.RepairBreaks(ctx); n != 0 {
		t.Errorf("second run repaired %d", n)
	}
}
