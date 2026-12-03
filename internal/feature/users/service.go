// Package users holds profiles and onboarding (invites, probation and trust come later).
package users

import (
	"context"
	"errors"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

var Colors = []string{"violet", "teal", "orange", "blue", "pink", "green"}

var handleRe = regexp.MustCompile(`^[a-zA-Z0-9_]{3,20}$`)

// Handles that would read as the site speaking.
var reserved = map[string]bool{"admin": true, "kukilog": true, "kukijar": true, "moderator": true, "support": true, "help": true}

type Service struct {
	pool *pgxpool.Pool
	q    *Queries
}

func NewService(pool *pgxpool.Pool) *Service { return &Service{pool: pool, q: New(pool)} }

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
	Color       string // empty picks one at random
}

func normalizeHandle(h string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(h), "@"))
}

// CheckHandle returns nil when the handle is valid and free, else a ValidationError saying why.
func (s *Service) CheckHandle(ctx context.Context, handle string) error {
	h := normalizeHandle(handle)
	if !handleRe.MatchString(h) {
		return apperr.Invalid("handle", "Use 3–20 characters: lowercase letters, numbers or underscores")
	}
	_, err := s.q.GetUserByHandle(ctx, h)
	if reserved[h] || err == nil {
		return taken(h)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	return nil
}

func taken(h string) error {
	return apperr.Invalid("handle", "@"+h+" is taken. Try @"+h+"_reads or @"+h+"_learns")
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

	handle := normalizeHandle(in.Handle)
	name := strings.TrimSpace(in.DisplayName)
	color := in.Color
	if color == "" {
		color = Colors[rand.IntN(len(Colors))]
	}
	switch {
	case name == "" || utf8.RuneCountInString(name) > 50:
		return nil, apperr.Invalid("display_name", "Enter a name up to 50 characters")
	case !slices.Contains(Colors, color):
		return nil, apperr.Invalid("color", "Pick one of the colors")
	}
	if err := s.CheckHandle(ctx, handle); err != nil {
		return nil, err
	}

	u, err := s.q.CreateUser(ctx, CreateUserParams{ID: actor.UserID, Handle: handle, DisplayName: name, Color: color})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "users_handle_key" {
		return nil, taken(handle) // lost a race with another signup
	}
	return &u, err
}

func (s *Service) ByHandle(ctx context.Context, handle string) (*User, error) {
	u, err := s.q.GetUserByHandle(ctx, strings.TrimPrefix(handle, "@"))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrNotFound
	}
	return &u, err
}

type ProfileInput struct {
	DisplayName string
	Bio         string
	Color       string
}

// UpdateProfile changes the actor's name, bio and color. Handles can't change yet.
func (s *Service) UpdateProfile(ctx context.Context, actor *auth.Actor, in ProfileInput) (*User, error) {
	if actor == nil {
		return nil, apperr.ErrForbidden
	}
	name := strings.Join(strings.Fields(in.DisplayName), " ")
	bio := strings.TrimSpace(in.Bio)
	switch {
	case name == "":
		return nil, apperr.Invalid("display_name", "Enter a name. It can be your real name or what people call you.")
	case utf8.RuneCountInString(name) > 50 || strings.IndexFunc(name, unicode.IsControl) >= 0:
		return nil, apperr.Invalid("display_name", "Use up to 50 characters, without special control characters.")
	case utf8.RuneCountInString(bio) > 160:
		return nil, apperr.Invalid("bio", "Keep your bio under 160 characters")
	case !slices.Contains(Colors, in.Color):
		return nil, apperr.Invalid("color", "Pick one of the colors")
	}
	u, err := s.q.UpdateProfile(ctx, UpdateProfileParams{ID: actor.UserID, DisplayName: name, Bio: bio, Color: in.Color})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrNotFound
	}
	return &u, err
}

// SetAvatar points the actor's profile at a photo in the media bucket, or back to initials when path
// is nil. It returns the previous path so the caller can delete that file.
func (s *Service) SetAvatar(ctx context.Context, actor *auth.Actor, path *string) (previous *string, err error) {
	if actor == nil {
		return nil, apperr.ErrForbidden
	}
	u, err := s.Get(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	err = s.q.SetAvatar(ctx, SetAvatarParams{ID: actor.UserID, AvatarPath: path})
	return u.AvatarPath, err
}

// Probation is progress toward leaving probation, as the house rules describe it.
type Probation struct {
	People, Posts int  // members who valued your kukis (3 needed), and across how many kukis (2 needed)
	Folded        bool // a kuki of yours is folded
	DaysLeft      int  // until a week since your first kuki
}

func (p Probation) PeopleOK() bool { return p.People >= 3 }
func (p Probation) PostsOK() bool  { return p.Posts >= 2 }
func (p Probation) WeekOK() bool   { return p.DaysLeft <= 0 }

func (s *Service) Probation(ctx context.Context, userID string) (Probation, error) {
	r, err := s.q.ProbationProgress(ctx, userID)
	if err != nil {
		return Probation{}, err
	}
	days := int(math.Ceil(time.Until(r.FirstPost.Add(7*24*time.Hour)).Hours() / 24))
	return Probation{People: int(r.People), Posts: int(r.Posts), Folded: r.Folded, DaysLeft: max(days, 0)}, nil
}
