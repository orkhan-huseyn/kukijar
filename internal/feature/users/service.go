// Package users holds profiles and onboarding (invites, probation and trust come later).
package users

import (
	"context"
	"errors"
	"math/rand/v2"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

var Colors = []string{"violet", "teal", "orange", "blue"}

var handleRe = regexp.MustCompile(`^[a-zA-Z0-9_]{3,20}$`)

// Handles that would read as the site speaking.
var reserved = map[string]bool{"admin": true, "kukilog": true, "moderator": true, "support": true, "help": true}

type Service struct{ q *Queries }

func NewService(pool *pgxpool.Pool) *Service { return &Service{q: New(pool)} }

func (s *Service) Get(ctx context.Context, id string) (*User, error) {
	u, err := s.q.GetUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrNotFound
	}
	return &u, err
}

type OnboardInput struct {
	Handle      string
	DisplayName string
}

// Onboard creates the profile for a newly signed-in actor. Calling it again returns the existing profile.
func (s *Service) Onboard(ctx context.Context, actor *auth.Actor, in OnboardInput) (*User, error) {
	if actor == nil {
		return nil, apperr.ErrForbidden
	}
	if u, err := s.Get(ctx, actor.UserID); err == nil {
		return u, nil
	} else if !errors.Is(err, apperr.ErrNotFound) {
		return nil, err
	}

	handle := strings.TrimPrefix(strings.TrimSpace(in.Handle), "@")
	name := strings.TrimSpace(in.DisplayName)
	switch {
	case !handleRe.MatchString(handle):
		return nil, apperr.Invalid("handle", "Use 3 to 20 letters, numbers or underscores.")
	case reserved[strings.ToLower(handle)]:
		return nil, apperr.Invalid("handle", "That handle is taken.")
	case name == "" || utf8.RuneCountInString(name) > 50:
		return nil, apperr.Invalid("display_name", "Enter a name up to 50 characters.")
	}

	u, err := s.q.CreateUser(ctx, CreateUserParams{
		ID: actor.UserID, Handle: handle, DisplayName: name, Color: Colors[rand.IntN(len(Colors))],
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_handle_key" {
		return nil, apperr.Invalid("handle", "That handle is taken.")
	}
	return &u, err
}
