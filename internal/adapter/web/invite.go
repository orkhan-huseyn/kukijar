package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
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
		Login:   templates.LoginState{Enabled: s.auth != nil, Next: "/invite/" + code},
	}
	if u := userFrom(r.Context()); u != nil {
		pg.Member = !u.Probation
		if u.Probation {
			ts, err := s.tracks.ByOwner(r.Context(), u.ID)
			if err != nil {
				logErr(r, "viewer tracks", err)
			}
			pg.OnProbation = len(ts) > 0
		}
	}
	// The "is learning" line is a nice-to-have: a failed lookup only hides it.
	if ts, err := s.tracks.ByOwner(r.Context(), inv.Inviter.ID); err == nil {
		for _, t := range ts {
			if t.Status == "active" && len(pg.InviterTracks) < 2 {
				pg.InviterTracks = append(pg.InviterTracks, templates.Link{Title: t.Title, URL: "/@" + inv.Inviter.Handle + "/" + t.Slug})
			}
		}
	} else {
		logErr(r, "inviter tracks", err)
	}
	p := s.page(r, inv.Inviter.DisplayName+" invited you to post on kukijar", "")
	p.Canonical = s.cfg.AppURL + "/invite/" + code
	p.Description = inviteSummary(pg)
	p.NoIndex = true // a personal link: previews yes, search results no
	if inv.Inviter.AvatarPath != nil && *inv.Inviter.AvatarPath != "" {
		p.OGThumb = templates.MediaPrefix + *inv.Inviter.AvatarPath
	}
	s.render(w, r, status, templates.Invite(p, pg))
}

// inviteSummary is the link-preview text: the note, what the inviter learns, what the invite gives.
func inviteSummary(inv templates.InvitePage) string {
	first := inv.InviterName
	if f := strings.Fields(first); len(f) > 0 {
		first = f[0]
	}
	var parts []string
	if inv.Note != "" {
		parts = append(parts, "“"+inv.Note+"” — "+first+".")
	}
	if len(inv.InviterTracks) > 0 {
		titles := make([]string, len(inv.InviterTracks))
		for i, t := range inv.InviterTracks {
			titles[i] = t.Title
		}
		parts = append(parts, first+" is learning "+strings.Join(titles, " and ")+".")
	}
	if inv.State == "valid" {
		parts = append(parts, "Accept to start your own tracks and share what you learn as kukis. Single-use invite, expires on "+inv.Expires+".")
	} else {
		parts = append(parts, "This invite can no longer be used, but kukijar is open to read.")
	}
	return strings.Join(parts, " ")
}

func (s *Server) myInviteRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /invites", s.invitesPage)
	mux.HandleFunc("POST /invites", s.createInvite)
	mux.HandleFunc("POST /invites/{code}/cancel", s.cancelInvite)
}

func (s *Server) invitesPage(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	s.renderInvites(w, r, http.StatusOK, templates.InvitesPage{})
}

func (s *Server) createInvite(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	forName, note := r.PostFormValue("for_name"), r.PostFormValue("note")
	inv, err := s.users.CreateInvite(r.Context(), auth.ActorFrom(r.Context()), forName, note)
	var ve *apperr.ValidationError
	switch {
	case err == nil:
		http.Redirect(w, r, "/invites?new="+url.QueryEscape(inv.Code), http.StatusSeeOther)
	case errors.As(err, &ve):
		s.renderInvites(w, r, http.StatusUnprocessableEntity, templates.InvitesPage{ForName: forName, Note: note, Errors: map[string]string{ve.Field: ve.Msg}})
	case errors.Is(err, apperr.ErrForbidden): // no invites left or on probation: the page explains which
		http.Redirect(w, r, "/invites", http.StatusSeeOther)
	default:
		s.fail(w, r, err)
	}
}

func (s *Server) cancelInvite(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	err := s.users.CancelInvite(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("code"))
	var ve *apperr.ValidationError
	if err != nil && !errors.As(err, &ve) { // already used/expired/cancelled: just show the current list
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/invites", http.StatusSeeOther)
}

func (s *Server) renderInvites(w http.ResponseWriter, r *http.Request, status int, pg templates.InvitesPage) {
	mine, err := s.users.MyInvites(r.Context(), auth.ActorFrom(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pg.Left, pg.Probation = mine.Left, mine.Probation
	newCode := r.URL.Query().Get("new")
	now := time.Now()
	for _, row := range mine.Invites {
		inv := row.Invite
		ir := templates.InviteRow{Code: inv.Code, Who: inv.ForName, URL: s.cfg.AppURL + "/invite/" + inv.Code}
		createdOn := inv.CreatedAt.Format("Jan 2")
		created := "Created " + createdOn
		switch users.InviteStateAt(inv, now) {
		case users.InviteUsed:
			ir.Status, ir.Accepted, ir.Handle = "Accepted", true, row.UsedHandle
			ir.Who, ir.Photo = *row.UsedName, row.UsedPhoto
			ir.Color = *row.UsedColor
			ir.Meta = "Joined " + inv.UsedAt.Format("Jan 2")
			ir.MetaShort = ir.Meta
		case users.InviteCancelled:
			ir.Status, ir.Meta, ir.MetaShort = "Cancelled", "Cancelled · invite returned to you", createdOn+" · cancelled, returned"
		case users.InviteExpired:
			ir.Status, ir.Meta, ir.MetaShort = "Expired", created+" · not used, invite returned", createdOn+" · not used, returned"
		default:
			ir.Status, ir.Pending = "Pending", true
			ir.Expires = inv.ExpiresAt.Format("Jan 2")
			ir.Meta = created + " · expires " + ir.Expires
			ir.MetaShort = createdOn + " · expires " + ir.Expires
			if inv.Code == newCode {
				pg.Created = &ir
			}
		}
		if ir.Who == "" {
			ir.Who = "No name"
		}
		pg.Invites = append(pg.Invites, ir)
	}
	s.render(w, r, status, templates.Invites(s.page(r, "Invite someone · kukijar", "me"), pg))
}
