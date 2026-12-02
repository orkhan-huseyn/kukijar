package users

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

type InviteState string

const (
	InviteValid   InviteState = "valid"
	InviteUsed    InviteState = "used"
	InviteExpired InviteState = "expired"
)

type InviteView struct {
	Code      string
	Inviter   User
	Note      string
	ExpiresAt time.Time
	State     InviteState
}

func inviteState(inv Invite, now time.Time) InviteState {
	switch {
	case inv.UsedBy != nil:
		return InviteUsed
	case !now.Before(inv.ExpiresAt):
		return InviteExpired
	}
	return InviteValid
}

// Invite returns an invite for its landing page, or apperr.ErrNotFound.
func (s *Service) Invite(ctx context.Context, code string) (*InviteView, error) {
	row, err := s.q.GetInvite(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &InviteView{Code: code, Inviter: row.User, Note: row.Invite.Note, ExpiresAt: row.Invite.ExpiresAt,
		State: inviteState(row.Invite, time.Now())}, nil
}

// CreateInvite spends one of the actor's invites. Only posters off probation have invites.
func (s *Service) CreateInvite(ctx context.Context, actor *auth.Actor, note string) (*Invite, error) {
	if actor == nil {
		return nil, apperr.ErrForbidden
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 280 {
		return nil, apperr.Invalid("note", "Keep the note under 280 characters")
	}
	var inv Invite
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.SpendInvite(ctx, actor.UserID)
		if err != nil {
			return err
		}
		if n == 0 {
			return apperr.ErrForbidden
		}
		inv, err = q.CreateInvite(ctx, CreateInviteParams{Code: rand.Text()[:12], CreatedBy: actor.UserID, Note: note})
		return err
	})
	return &inv, err
}

// AcceptInvite gives the actor posting rights, recording who vouched for them. Each invite works once.
func (s *Service) AcceptInvite(ctx context.Context, actor *auth.Actor, code string) error {
	if actor == nil {
		return apperr.ErrForbidden
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		u, err := q.GetUser(ctx, actor.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrForbidden // must finish onboarding first
		} else if err != nil {
			return err
		}
		inv, err := q.LockInvite(ctx, code)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrNotFound
		} else if err != nil {
			return err
		}
		switch {
		case inviteState(inv, time.Now()) != InviteValid:
			return apperr.Invalid("invite", "This invite can't be used anymore")
		case inv.CreatedBy == u.ID:
			return apperr.Invalid("invite", "You can't accept your own invite")
		case u.CanPost:
			return apperr.Invalid("invite", "You can already post")
		}
		if err := q.UseInvite(ctx, UseInviteParams{Code: code, UsedBy: &u.ID}); err != nil {
			return err
		}
		return q.SetCanPost(ctx, SetCanPostParams{ID: u.ID, InvitedBy: &inv.CreatedBy})
	})
}
