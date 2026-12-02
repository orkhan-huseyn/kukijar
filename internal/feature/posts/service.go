// Package posts holds learnings: 1–10 chunks posted to one of the author's tracks.
package posts

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oklog/ulid/v2"

	"github.com/orkhan-huseyn/kukilog/internal/feature/users"
	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	"github.com/orkhan-huseyn/kukilog/internal/platform/markdown"
)

const (
	MaxChunks     = 10
	MaxChunkRunes = 1000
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

// Allowance is how many posts the actor may still publish in the rolling 24 hours, out of limit.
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
	n, err := s.q.CountPostsSince(ctx, CountPostsSinceParams{AuthorID: u.ID, CreatedAt: time.Now().Add(-24 * time.Hour)})
	return max(limit-int(n), 0), limit, err
}

type CreateInput struct {
	TrackID string
	Chunks  []string
}

// Create publishes a post. Empty chunks are dropped; the rest are rendered and stored with their source.
func (s *Service) Create(ctx context.Context, actor *auth.Actor, in CreateInput) (string, error) {
	left, limit, err := s.Allowance(ctx, actor)
	if err != nil {
		return "", err
	}
	if limit == 0 {
		return "", apperr.ErrForbidden
	}
	if left == 0 {
		return "", apperr.ErrRateLimited
	}
	var chunks []string
	for _, c := range in.Chunks {
		if c = strings.TrimSpace(c); c != "" {
			chunks = append(chunks, c)
		}
	}
	switch {
	case len(chunks) == 0:
		return "", apperr.Invalid("chunks", "Write something first")
	case len(chunks) > MaxChunks:
		return "", apperr.Invalid("chunks", "A post can have up to 10 chunks")
	}
	for _, c := range chunks {
		if utf8.RuneCountInString(c) > MaxChunkRunes {
			return "", apperr.Invalid("chunks", "Each chunk can be up to 1,000 characters")
		}
	}
	rendered, err := s.Preview(chunks)
	if err != nil {
		return "", err
	}

	id := ulid.Make().String()
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		tr, err := q.GetTrackOwner(ctx, in.TrackID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && tr != actor.UserID) {
			return apperr.Invalid("track", "Pick one of your tracks")
		} else if err != nil {
			return err
		}
		if _, err := q.CreatePost(ctx, CreatePostParams{ID: id, AuthorID: actor.UserID, TrackID: in.TrackID}); err != nil {
			return err
		}
		for i, c := range chunks {
			if err := q.InsertChunk(ctx, InsertChunkParams{PostID: id, Position: int32(i + 1), BodyMd: c, BodyHtml: rendered[i]}); err != nil {
				return err
			}
		}
		return nil
	})
	return id, err
}
