// Package posts holds learnings: 1–10 chunks posted to one of the author's tracks.
package posts

import (
	"context"
	"errors"
	"regexp"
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
)

const (
	MaxChunks     = 10
	MaxChunkRunes = 1000
	MaxImages     = 4
	dailyLimit    = 3
	probationCap  = 1
	// maxSourceBytes bounds the stored source; it leaves room for 4 image links on top of 1,000 characters.
	maxSourceBytes = 3000
)

var imageMarkdown = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)

// TextLength is a chunk's length as the limit counts it: image links are free.
func TextLength(chunk string) int {
	return utf8.RuneCountInString(imageMarkdown.ReplaceAllString(chunk, ""))
}

type Service struct {
	pool  *pgxpool.Pool
	q     *Queries
	users *users.Service
	md    *markdown.Renderer
}

func NewService(pool *pgxpool.Pool, u *users.Service, md *markdown.Renderer) *Service {
	return &Service{pool: pool, q: New(pool), users: u, md: md}
}

// Preview renders chunks exactly as the post page will, without saving.
func (s *Service) Preview(chunks []string) ([]string, error) {
	out := make([]string, 0, len(chunks))
	for _, c := range chunks {
		if strings.TrimSpace(c) == "" {
			continue
		}
		h, err := s.md.Render(c)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, nil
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
func (s *Service) Allowance(ctx context.Context, actor *auth.Actor) (left, limit int, err error) {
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
	today, err := s.q.CountPostsSince(ctx, CountPostsSinceParams{AuthorID: u.ID, CreatedAt: dayStart(ctx, now)})
	if err != nil {
		return 0, 0, err
	}
	day, err := s.q.CountPostsSince(ctx, CountPostsSinceParams{AuthorID: u.ID, CreatedAt: now.Add(-24 * time.Hour)})
	return max(min(limit-int(today), 2*limit-int(day)), 0), limit, err
}

type CreateInput struct {
	TrackID string
	Chunks  []string
}

// Create publishes a post. Empty chunks are dropped; the rest are rendered and stored with their source.
func (s *Service) Create(ctx context.Context, actor *auth.Actor, in CreateInput) (Post, error) {
	left, limit, err := s.Allowance(ctx, actor)
	if err != nil {
		return Post{}, err
	}
	if limit == 0 {
		return Post{}, apperr.ErrForbidden
	}
	if left == 0 {
		return Post{}, apperr.ErrRateLimited
	}
	chunks, rendered, err := s.prepare(in.Chunks)
	if err != nil {
		return Post{}, err
	}

	id := ulid.Make().String()
	var p Post
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		tr, err := q.GetTrackOwner(ctx, in.TrackID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && tr != actor.UserID) {
			return apperr.Invalid("track", "Pick one of your tracks")
		} else if err != nil {
			return err
		}
		if p, err = q.CreatePost(ctx, CreatePostParams{ID: id, AuthorID: actor.UserID, TrackID: in.TrackID, FirstChunk: chunks[0]}); err != nil {
			return err
		}
		for i, c := range chunks {
			if err := q.InsertChunk(ctx, InsertChunkParams{PostID: id, Position: int32(i + 1), BodyMd: c, BodyHtml: rendered[i]}); err != nil {
				return err
			}
		}
		_, err = s.users.MaybeEndProbation(ctx, tx, actor.UserID) // the slow route counts kukis
		return err
	})
	return p, err
}

// prepare drops empty chunks, checks the limits and renders the rest.
func (s *Service) prepare(in []string) (chunks, rendered []string, err error) {
	for _, c := range in {
		if c = strings.TrimSpace(c); c != "" {
			chunks = append(chunks, c)
		}
	}
	switch {
	case len(chunks) == 0:
		return nil, nil, apperr.Invalid("chunks", "Write something first")
	case len(chunks) > MaxChunks:
		return nil, nil, apperr.Invalid("chunks", "A kuki can have up to 10 chunks")
	}
	for _, c := range chunks {
		if TextLength(c) > MaxChunkRunes || len(c) > maxSourceBytes {
			return nil, nil, apperr.Invalid("chunks", "Each chunk can be up to 1,000 characters")
		}
	}
	if rendered, err = s.Preview(chunks); err != nil {
		return nil, nil, err
	}
	images := 0
	for _, h := range rendered {
		images += strings.Count(h, "<img ")
	}
	if images > MaxImages {
		return nil, nil, apperr.Invalid("chunks", "A kuki can have up to 4 images")
	}
	return chunks, rendered, nil
}

// Update replaces a post's chunks. Only its author may edit; edits don't count against the daily limit.
// Editing a folded post reopens it (reopened is true) and clears its Slop: new reactions decide.
func (s *Service) Update(ctx context.Context, actor *auth.Actor, id string, in []string) (reopened bool, err error) {
	if actor == nil {
		return false, apperr.ErrForbidden
	}
	chunks, rendered, err := s.prepare(in)
	if err != nil {
		return false, err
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
		if err := q.DeleteChunks(ctx, id); err != nil {
			return err
		}
		for i, c := range chunks {
			if err := q.InsertChunk(ctx, InsertChunkParams{PostID: id, Position: int32(i + 1), BodyMd: c, BodyHtml: rendered[i]}); err != nil {
				return err
			}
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
