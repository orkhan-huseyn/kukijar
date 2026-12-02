// Package saves holds private bookmarks. Nobody else ever sees what someone saved.
package saves

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

type Service struct{ q *Queries }

func NewService(pool *pgxpool.Pool) *Service { return &Service{q: New(pool)} }

// Set saves or unsaves a post for the actor.
func (s *Service) Set(ctx context.Context, actor *auth.Actor, postID string, on bool) error {
	if actor == nil {
		return apperr.ErrForbidden
	}
	if !on {
		return s.q.Unsave(ctx, UnsaveParams{UserID: actor.UserID, PostID: postID})
	}
	ok, err := s.q.PostExists(ctx, postID)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.ErrNotFound
	}
	return s.q.Save(ctx, SaveParams{UserID: actor.UserID, PostID: postID})
}

// Among reports which of the posts the actor has saved.
func (s *Service) Among(ctx context.Context, actor *auth.Actor, postIDs []string) (map[string]bool, error) {
	out := map[string]bool{}
	if actor == nil || len(postIDs) == 0 {
		return out, nil
	}
	ids, err := s.q.SavedAmong(ctx, SavedAmongParams{UserID: actor.UserID, PostIds: postIDs})
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}
