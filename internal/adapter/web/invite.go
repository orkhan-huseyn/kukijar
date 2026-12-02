package web

import (
	"errors"
	"net/http"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

func (s *Server) inviteRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /invite/{code}", s.invitePage)
	mux.HandleFunc("POST /invite/{code}/accept", s.inviteAccept)
}

func (s *Server) invitePage(w http.ResponseWriter, r *http.Request) {
	s.renderInvite(w, r, http.StatusOK, "")
}

func (s *Server) inviteAccept(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	err := s.users.AcceptInvite(r.Context(), auth.ActorFrom(r.Context()), code)
	var ve *apperr.ValidationError
	switch {
	case err == nil:
		http.Redirect(w, r, "/", http.StatusSeeOther) // shortcut: send to /write once tracks exist (milestone 3)
	case errors.As(err, &ve):
		s.renderInvite(w, r, http.StatusUnprocessableEntity, ve.Msg)
	case errors.Is(err, apperr.ErrNotFound):
		s.notFound(w, r)
	case errors.Is(err, apperr.ErrForbidden):
		http.Redirect(w, r, "/login?next=/invite/"+code, http.StatusSeeOther)
	default:
		logErr(r, "accept invite", err)
		s.serverError(w, r)
	}
}

func (s *Server) renderInvite(w http.ResponseWriter, r *http.Request, status int, errMsg string) {
	code := r.PathValue("code")
	inv, err := s.users.Invite(r.Context(), code)
	if errors.Is(err, apperr.ErrNotFound) {
		s.notFound(w, r)
		return
	} else if err != nil {
		logErr(r, "get invite", err)
		s.serverError(w, r)
		return
	}
	pg := templates.InvitePage{
		Code: code, State: string(inv.State), Note: inv.Note, Error: errMsg,
		InviterName: inv.Inviter.DisplayName, InviterColor: inv.Inviter.Color, InviterPhoto: inv.Inviter.AvatarPath,
		Expires: inv.ExpiresAt.Format("2 January"),
		Login:   templates.LoginState{Enabled: s.auth != nil, MagicLink: s.cfg.MagicLinkEnabled, Next: "/invite/" + code},
	}
	if u := userFrom(r.Context()); u != nil {
		pg.CanPost = u.CanPost
	}
	s.render(w, r, status, templates.Invite(s.page(r, inv.Inviter.DisplayName+" invited you · kukilog", ""), pg))
}
