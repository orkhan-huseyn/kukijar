// Package posts holds learnings: 1–10 chunks posted to one of the author's tracks.
package posts

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oklog/ulid/v2"

	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
	"github.com/orkhan-huseyn/kukijar/internal/platform/storage"
)

const (
	MaxChunks     = 10
	MaxChunkRunes = 1000
	MaxImages     = 4
	dailyLimit    = 3
	probationCap  = 1
)

type Service struct {
	pool  *pgxpool.Pool
	q     *Queries
	users *users.Service
	md    *markdown.Renderer
}

func NewService(pool *pgxpool.Pool, u *users.Service, md *markdown.Renderer) *Service {
	return &Service{pool: pool, q: New(pool), users: u, md: md}
}

type zoneKey struct{}

// WithZone sets the viewer's time zone, whose midnight resets the daily allowance.
func WithZone(ctx context.Context, loc *time.Location) context.Context {
	return context.WithValue(ctx, zoneKey{}, loc)
}

// ZoneOf parses an IANA zone name such as "Asia/Baku"; empty or unknown names give UTC.
func ZoneOf(name string) *time.Location {
	if name == "" || len(name) > 64 {
		return time.UTC
	}
	if loc, err := time.LoadLocation(name); err == nil {
		return loc
	}
	return time.UTC
}

// dayStart is the last midnight in the zone from ctx (UTC when unset).
func dayStart(ctx context.Context, now time.Time) time.Time {
	loc, _ := ctx.Value(zoneKey{}).(*time.Location)
	if loc == nil {
		loc = time.UTC
	}
	y, m, d := now.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

// Allowance is how many posts the actor may still publish today, out of limit. Today starts at midnight in
// the viewer's zone; since the client picks the zone, the last 24 hours are also capped at twice the limit,
// the most an honest user can post across one midnight, so switching zones gains nothing more.
// Drafts waiting to post count as posted.
func (s *Service) Allowance(ctx context.Context, actor *auth.Actor) (left, limit int, err error) {
	return s.allowance(ctx, s.q, actor)
}

func (s *Service) allowance(ctx context.Context, q *Queries, actor *auth.Actor) (left, limit int, err error) {
	if actor == nil {
		return 0, 0, apperr.ErrForbidden
	}
	u, err := s.users.Get(ctx, actor.UserID)
	if err != nil {
		return 0, 0, err
	}
	if !u.CanPost {
		return 0, 0, nil
	}
	limit = dailyLimit
	if u.Probation {
		limit = probationCap
	}
	now := time.Now()
	today, err := q.CountPostsSince(ctx, CountPostsSinceParams{AuthorID: u.ID, CreatedAt: dayStart(ctx, now)})
	if err != nil {
		return 0, 0, err
	}
	day, err := q.CountPostsSince(ctx, CountPostsSinceParams{AuthorID: u.ID, CreatedAt: now.Add(-24 * time.Hour)})
	return max(min(limit-int(today), 2*limit-int(day)), 0), limit, err
}

// Reserve takes one of today's places inside the caller's transaction, after locking the author's row so two
// tabs can't both take the last one. The caller then publishes or marks a draft as posting in the same tx.
func (s *Service) Reserve(ctx context.Context, tx pgx.Tx, actor *auth.Actor) error {
	q := s.q.WithTx(tx)
	if err := q.LockUser(ctx, actor.UserID); err != nil {
		return err
	}
	left, limit, err := s.allowance(ctx, q, actor)
	switch {
	case err != nil:
		return err
	case limit == 0:
		return apperr.ErrForbidden
	case left == 0:
		return apperr.ErrRateLimited
	}
	return nil
}

type CreateInput struct {
	TrackID string
	Content Content
}

// Create publishes a post at once (the app API); the web editor posts through drafts and its 10-second wait.
func (s *Service) Create(ctx context.Context, actor *auth.Actor, in CreateInput) (Post, error) {
	var p Post
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.Reserve(ctx, tx, actor); err != nil {
			return err
		}
		var err error
		p, err = s.Publish(ctx, tx, actor.UserID, in.TrackID, in.Content)
		return err
	})
	return p, err
}

// Publish creates the post inside the caller's transaction; its created_at is this moment.
// The caller has already checked posting access and the daily limit.
func (s *Service) Publish(ctx context.Context, tx pgx.Tx, authorID, trackID string, c Content) (Post, error) {
	q := s.q.WithTx(tx)
	if err := s.checkTrack(ctx, q, authorID, trackID); err != nil {
		return Post{}, err
	}
	chunks, images, err := s.prepare(ctx, q, authorID, c)
	if err != nil {
		return Post{}, err
	}
	id := ulid.Make().String()
	p, err := q.CreatePost(ctx, CreatePostParams{ID: id, AuthorID: authorID, TrackID: trackID, FirstChunk: chunks[0].md})
	if err != nil {
		return Post{}, err
	}
	if err := s.insertChunks(ctx, q, id, authorID, chunks, images); err != nil {
		return Post{}, err
	}
	_, err = s.users.MaybeEndProbation(ctx, tx, authorID) // the slow route counts kukis
	return p, err
}

// Validate is everything Publish checks, without writing: posting a draft runs it before the wait starts.
func (s *Service) Validate(ctx context.Context, tx pgx.Tx, authorID string, trackID *string, c Content) error {
	q := s.q.WithTx(tx)
	if trackID == nil {
		return apperr.Invalid("track", "Pick a track for this kuki")
	}
	if err := s.checkTrack(ctx, q, authorID, *trackID); err != nil {
		return err
	}
	_, _, err := s.prepare(ctx, q, authorID, c)
	return err
}

func (s *Service) checkTrack(ctx context.Context, q *Queries, authorID, trackID string) error {
	owner, err := q.GetTrackOwner(ctx, trackID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && owner != authorID) {
		return apperr.Invalid("track", "Pick one of your tracks")
	}
	return err
}

type prepared struct {
	md, html string
	content  []byte
}

// prepare drops empty chunks, checks the limits, and turns each chunk into Markdown and sanitized HTML.
// HTML is always made here from the content; the browser's is never trusted.
func (s *Service) prepare(ctx context.Context, q *Queries, authorID string, c Content) ([]prepared, []string, error) {
	if err := c.Check(); err != nil {
		return nil, nil, err
	}
	var keep []ChunkContent
	var ids []string
	for _, ch := range c.Chunks {
		if ch.Empty() {
			continue
		}
		keep = append(keep, ch)
		for _, a := range ch.Blocks {
			if a.Type == "picture" && a.ImageID != "" {
				ids = append(ids, a.ImageID)
			}
		}
	}
	if len(keep) == 0 {
		return nil, nil, apperr.Invalid("chunks", "Write something first")
	}
	paths := map[string]string{}
	if len(ids) > 0 {
		rows, err := q.ImagePaths(ctx, ImagePathsParams{OwnerID: authorID, Ids: ids})
		if err != nil {
			return nil, nil, err
		}
		for _, r := range rows {
			paths[r.ID] = storage.PublicPrefix + r.StoragePath
		}
	}
	out := make([]prepared, 0, len(keep))
	images := 0
	for _, ch := range keep {
		if s.Length(ch) > MaxChunkRunes {
			return nil, nil, apperr.Invalid("chunks", "Each chunk can be up to 1,000 characters")
		}
		for _, a := range ch.Blocks {
			if a.Type == "picture" && a.ImageID != "" && paths[a.ImageID] == "" {
				return nil, nil, apperr.Invalid("chunks", "A picture didn’t finish uploading. Remove it or choose it again.")
			}
			if utf8.RuneCountInString(a.Alt) > MaxAlt {
				return nil, nil, apperr.Invalid("chunks", "Picture descriptions can be up to 300 characters")
			}
		}
		for i, b := range ch.Blocks {
			if b.Type == "text" {
				ch.Blocks[i].MD = trimEndBreaks(b.MD) // drafts and open tabs from before the editor fix still send them
			}
		}
		md := toMarkdown(ch, func(id string) string { return paths[id] })
		h, err := s.md.Render(md)
		if err != nil {
			return nil, nil, err
		}
		images += strings.Count(h, "<img ")
		js, err := json.Marshal(ch)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, prepared{md: md, html: h, content: js})
	}
	if images > MaxImages {
		return nil, nil, apperr.Invalid("chunks", "A kuki can have up to 4 pictures")
	}
	return out, ids, nil
}

func (s *Service) insertChunks(ctx context.Context, q *Queries, postID, authorID string, chunks []prepared, images []string) error {
	for i, c := range chunks {
		if err := q.InsertChunk(ctx, InsertChunkParams{PostID: postID, Position: int32(i + 1), BodyMd: c.md, BodyHtml: c.html, Content: c.content}); err != nil {
			return err
		}
	}
	if len(images) == 0 {
		return nil
	}
	return q.AttachImages(ctx, AttachImagesParams{PostID: &postID, OwnerID: authorID, Ids: images})
}

// Update replaces a post's chunks. Only its author may edit; edits don't count against the daily limit.
// Editing a folded post reopens it (reopened is true) and clears its Slop: new reactions decide.
func (s *Service) Update(ctx context.Context, actor *auth.Actor, id string, c Content) (reopened bool, err error) {
	if actor == nil {
		return false, apperr.ErrForbidden
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		author, err := q.GetPostAuthor(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrNotFound
		} else if err != nil {
			return err
		}
		if author != actor.UserID {
			return apperr.ErrForbidden
		}
		chunks, images, err := s.prepare(ctx, q, author, c)
		if err != nil {
			return err
		}
		if err := q.DeleteChunks(ctx, id); err != nil {
			return err
		}
		if err := s.insertChunks(ctx, q, id, author, chunks, images); err != nil {
			return err
		}
		n, err := q.Reopen(ctx, id)
		if err != nil {
			return err
		}
		if reopened = n > 0; reopened {
			if err := q.DeleteSlop(ctx, id); err != nil {
				return err
			}
		}
		return q.TouchPost(ctx, id)
	})
	return reopened, err
}

// ContentOf is a post's chunks in the editor's format, converting any chunk saved before chunks had content.
func ContentOf(chunks []Chunk) Content {
	c := Content{V: 1}
	for i, ch := range chunks {
		var cc ChunkContent
		if json.Unmarshal(ch.Content, &cc) != nil {
			cc = FromMarkdown(ch.BodyMd, "c"+strconv.Itoa(i+1))
		}
		if cc.Blocks == nil {
			cc.Blocks = []Block{}
		}
		c.Chunks = append(c.Chunks, cc)
	}
	return c
}

// Backfill gives every old chunk its content and ties old pictures to their posts, so unposted pictures
// can be private. It runs at start and is safe to repeat; rendered HTML is left exactly as it was.
func (s *Service) Backfill(ctx context.Context) (int, error) {
	done := 0
	for {
		rows, err := s.q.ChunksWithoutContent(ctx)
		if err != nil || len(rows) == 0 {
			if err == nil {
				err = s.q.AttachPostedImages(ctx)
			}
			return done, err
		}
		for _, r := range rows {
			js, err := json.Marshal(FromMarkdown(r.BodyMd, "c"+strconv.Itoa(int(r.Position))))
			if err != nil {
				return done, err
			}
			if err := s.q.SetChunkContent(ctx, SetChunkContentParams{PostID: r.PostID, Position: r.Position, Content: js}); err != nil {
				return done, err
			}
			done++
		}
	}
}

// RepairOrder saves every chunk still in the pre-blocks shape as blocks. That shape put attachments after
// the text, so kukis written as Markdown before the editor showed their code, quotes, pictures and
// formulas moved to the end. A chunk is rebuilt from its own Markdown only when that renders exactly
// what readers see now and the saved content doesn't; otherwise it keeps its saved content. What
// readers see (body_md, body_html) is never changed. Safe to repeat: rewritten chunks aren't old-shaped.
func (s *Service) RepairOrder(ctx context.Context) (rewritten, rebuilt int, err error) {
	for {
		rows, err := s.q.ChunksInOldShape(ctx)
		if err != nil || len(rows) == 0 {
			return rewritten, rebuilt, err
		}
		for _, r := range rows {
			var saved ChunkContent
			if err := json.Unmarshal(r.Content, &saved); err != nil {
				return rewritten, rebuilt, err
			}
			pick, changed := s.inOrder(saved, r.BodyMd)
			if changed {
				rebuilt++
			}
			js, err := json.Marshal(pick)
			if err != nil {
				return rewritten, rebuilt, err
			}
			if err := s.q.SetChunkContent(ctx, SetChunkContentParams{PostID: r.PostID, Position: r.Position, Content: js}); err != nil {
				return rewritten, rebuilt, err
			}
			rewritten++
		}
	}
}

// RepairBreaks removes the stray "\" the editor saved at the end of list items, rendering the chunk again.
// Only chunks whose text changes are written; safe to repeat.
func (s *Service) RepairBreaks(ctx context.Context) (int, error) {
	rows, err := s.q.ChunksWithEndBreaks(ctx)
	if err != nil {
		return 0, err
	}
	fixed := 0
	for _, r := range rows {
		var c ChunkContent
		if err := json.Unmarshal(r.Content, &c); err != nil {
			return fixed, err
		}
		changed := false
		for i, b := range c.Blocks {
			if t := trimEndBreaks(b.MD); b.Type == "text" && t != b.MD {
				c.Blocks[i].MD, changed = t, true
			}
		}
		if !changed {
			continue
		}
		md := toMarkdown(c, func(id string) string { return imageDest(r.BodyMd, id) })
		h, err := s.md.Render(md)
		if err != nil {
			return fixed, err
		}
		js, err := json.Marshal(c)
		if err != nil {
			return fixed, err
		}
		if err := s.q.SetChunkBody(ctx, SetChunkBodyParams{PostID: r.PostID, Position: r.Position, BodyMd: md, BodyHtml: h, Content: js}); err != nil {
			return fixed, err
		}
		fixed++
	}
	return fixed, nil
}

// inOrder is saved, or the chunk rebuilt from bodyMD when only the rebuild renders the same as bodyMD.
// Pictures are compared at the addresses bodyMD uses, so only the order and the text decide.
func (s *Service) inOrder(saved ChunkContent, bodyMD string) (ChunkContent, bool) {
	want, err := s.md.Render(bodyMD)
	if err != nil {
		return saved, false
	}
	urls := map[string]string{}
	rebuilt := FromMarkdown(bodyMD, saved.ID)
	for _, b := range rebuilt.Blocks {
		if b.Type == "picture" {
			urls[b.ImageID] = imageDest(bodyMD, b.ImageID)
		}
	}
	same := func(c ChunkContent) bool {
		h, err := s.md.Render(toMarkdown(c, func(id string) string { return urls[id] }))
		return err == nil && h == want
	}
	if same(saved) || !same(rebuilt) {
		return saved, false
	}
	return rebuilt, true
}

// LastTrack is the track the user last posted to, or "".
func (s *Service) LastTrack(ctx context.Context, userID string) string {
	id, _ := s.q.LastTrack(ctx, userID)
	return id
}

// ChunkHTML is a chunk rendered as readers will see it, pictures at the given URLs.
func (s *Service) ChunkHTML(c ChunkContent, images map[string]string) string {
	return s.TextHTML(toMarkdown(c, func(id string) string { return images[id] }))
}

// TextHTML is Markdown text rendered for the editor to start from; sanitized like any post.
func (s *Service) TextHTML(md string) string {
	h, _ := s.md.Render(md)
	return h
}

// ImageURLs maps the owner's picture ids in c to where they're served, so the editor can show them.
func (s *Service) ImageURLs(ctx context.Context, ownerID string, c Content) (map[string]string, error) {
	var ids []string
	for _, ch := range c.Chunks {
		for _, a := range ch.Blocks {
			if a.Type == "picture" && a.ImageID != "" {
				ids = append(ids, a.ImageID)
			}
		}
	}
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ImagePaths(ctx, ImagePathsParams{OwnerID: ownerID, Ids: ids})
	for _, r := range rows {
		out[r.ID] = storage.PublicPrefix + r.StoragePath
	}
	return out, err
}
