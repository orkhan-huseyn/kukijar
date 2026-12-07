package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

func (s *Server) writeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /write", s.writeForm)
	mux.HandleFunc("POST /write", s.writeSubmit)
	mux.HandleFunc("POST /write/preview", s.writePreview)
	mux.HandleFunc("POST /write/invite", s.writeInvite)
	mux.HandleFunc("GET /p/{id}/edit", s.editForm)
	mux.HandleFunc("POST /p/{id}/edit", s.editSubmit)
}

func (s *Server) writeForm(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	if !userFrom(r.Context()).CanPost {
		s.renderNoInvite(w, r, http.StatusOK, templates.NoInvitePage{})
		return
	}
	s.renderWrite(w, r, http.StatusOK, templates.WritePage{TrackID: r.URL.Query().Get("track"), Chunks: []string{""}})
}

// writeSubmit handles every composer button, so the editor works without JavaScript:
// add/delete/move chunks, switch to preview, or post.
func (s *Server) writeSubmit(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	wp := composerForm(r)
	if wp.TrackID == "new" {
		http.Redirect(w, r, "/tracks/new?next=/write", http.StatusSeeOther)
		return
	}
	if r.PostFormValue("action") == "post" {
		p, err := s.posts.Create(r.Context(), auth.ActorFrom(r.Context()), posts.CreateInput{TrackID: wp.TrackID, Content: mdContent(wp.Chunks)})
		if err == nil {
			http.Redirect(w, r, "/p/"+p.Slug, http.StatusSeeOther)
			return
		}
		if wp.Error = composerError(err); wp.Error == "" {
			s.fail(w, r, err)
			return
		}
	} else if err := s.composerAction(r, &wp); err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderWrite(w, r, http.StatusOK, wp)
}

// mdContent converts the old editor's Markdown chunks to content.
func mdContent(chunks []string) posts.Content {
	c := posts.Content{V: 1}
	for i, md := range chunks {
		c.Chunks = append(c.Chunks, posts.FromMarkdown(md, "c"+strconv.Itoa(i+1)))
	}
	return c
}

func composerForm(r *http.Request) templates.WritePage {
	r.ParseForm()
	wp := templates.WritePage{TrackID: r.PostFormValue("track"), Chunks: r.PostForm["chunk"]}
	if len(wp.Chunks) == 0 {
		wp.Chunks = []string{""}
	}
	return wp
}

// composerAction applies the non-publishing buttons: add, del-N, up-N, down-N, preview.
func (s *Server) composerAction(r *http.Request, wp *templates.WritePage) error {
	action := r.PostFormValue("action")
	op, idx, _ := strings.Cut(action, "-")
	i, _ := strconv.Atoi(idx)
	inRange := i >= 0 && i < len(wp.Chunks)
	switch {
	case action == "add" && len(wp.Chunks) < posts.MaxChunks:
		wp.Chunks = append(wp.Chunks, "")
	case op == "del" && inRange && len(wp.Chunks) > 1:
		wp.Chunks = slices.Delete(wp.Chunks, i, i+1)
	case op == "up" && inRange && i > 0:
		wp.Chunks[i-1], wp.Chunks[i] = wp.Chunks[i], wp.Chunks[i-1]
	case op == "down" && inRange && i < len(wp.Chunks)-1:
		wp.Chunks[i+1], wp.Chunks[i] = wp.Chunks[i], wp.Chunks[i+1]
	case action == "preview":
		html, err := s.posts.Preview(wp.Chunks)
		if err != nil {
			return err
		}
		wp.Preview = append([]string{}, html...)
	}
	return nil
}

// composerError turns a publishing error into a message shown above the draft, or "" if it isn't one.
func composerError(err error) string {
	var ve *apperr.ValidationError
	switch {
	case errors.As(err, &ve):
		return ve.Msg
	case errors.Is(err, apperr.ErrRateLimited):
		return "You’ve used today’s posts. Your draft is still here; post it tomorrow."
	}
	return ""
}

// writePreview is the htmx partial for the Preview tab; it uses the post page's renderer.
func (s *Server) writePreview(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	html, err := s.posts.Preview(r.PostForm["chunk"])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.PreviewChunks(html))
}

func (s *Server) renderWrite(w http.ResponseWriter, r *http.Request, status int, wp templates.WritePage) {
	actor := auth.ActorFrom(r.Context())
	var err error
	if !userFrom(r.Context()).CanPost {
		s.fail(w, r, apperr.ErrForbidden)
		return
	}
	if wp.PostID != "" { // editing: the track is fixed and edits don't use the daily allowance
		p := s.page(r, "Edit kuki · kukijar", "")
		p.Content = true
		s.render(w, r, status, templates.Write(p, wp))
		return
	}
	if wp.Tracks, err = s.tracks.ByOwner(r.Context(), actor.UserID); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(wp.Tracks) == 0 {
		http.Redirect(w, r, "/tracks/new?next=/write", http.StatusSeeOther)
		return
	}
	if !slices.ContainsFunc(wp.Tracks, func(t trackRow) bool { return t.ID == wp.TrackID }) {
		wp.TrackID = wp.Tracks[0].ID
	}
	if wp.Left, wp.Limit, err = s.posts.Allowance(r.Context(), actor); err != nil {
		s.fail(w, r, err)
		return
	}
	p := s.page(r, "Post a kuki · kukijar", "")
	p.Content = true
	s.render(w, r, status, templates.Write(p, wp))
}

// writeInvite checks an invite link pasted by someone who can't post yet, so they can open it.
func (s *Server) writeInvite(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	if userFrom(r.Context()).CanPost {
		http.Redirect(w, r, "/write", http.StatusSeeOther)
		return
	}
	raw := r.PostFormValue("code")
	ni := templates.NoInvitePage{Code: raw}
	code := inviteCode(raw)
	if code == "" {
		ni.Error = "Paste your invite link first."
		s.renderNoInvite(w, r, http.StatusUnprocessableEntity, ni)
		return
	}
	inv, err := s.users.Invite(r.Context(), code)
	switch {
	case errors.Is(err, apperr.ErrNotFound):
		host := strings.TrimPrefix(strings.TrimPrefix(s.cfg.AppURL, "https://"), "http://")
		ni.Error = "That doesn’t look like an invite. Invite links look like " + host + "/invite/ followed by 12 letters and numbers."
	case err != nil:
		s.fail(w, r, err)
		return
	case inv.State != users.InviteValid:
		ni.Error = "This invite was already used or has expired. Ask the member who sent it for a new one; their unused invite comes back to them."
	default:
		ni.Found = &templates.FoundInvite{Code: inv.Code, InviterName: inv.Inviter.DisplayName, InviterColor: inv.Inviter.Color,
			InviterPhoto: inv.Inviter.AvatarPath, Expires: inv.ExpiresAt.Format("2 January")}
	}
	status := http.StatusOK
	if ni.Error != "" {
		status = http.StatusUnprocessableEntity
	}
	s.renderNoInvite(w, r, status, ni)
}

// inviteCode takes the code out of a pasted invite link, or returns a bare code as it is.
func inviteCode(raw string) string {
	s := strings.TrimSpace(raw)
	if _, after, ok := strings.Cut(s, "/invite/"); ok {
		s = after
	}
	s, _, _ = strings.Cut(s, "?")
	s, _, _ = strings.Cut(s, "#")
	return strings.ToUpper(strings.Trim(s, "/ "))
}

func (s *Server) renderNoInvite(w http.ResponseWriter, r *http.Request, status int, ni templates.NoInvitePage) {
	p := s.page(r, "Post a kuki · kukijar", "")
	s.render(w, r, status, templates.NoInvite(p, ni))
}

type trackRow = tracks.ListTracksByOwnerRow

func (s *Server) editForm(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	t, err := s.posts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if t.Post.AuthorID != userFrom(r.Context()).ID {
		s.fail(w, r, apperr.ErrForbidden)
		return
	}
	wp := templates.WritePage{PostID: t.Post.ID, TrackTitle: t.Track.Title}
	for _, c := range t.Chunks {
		wp.Chunks = append(wp.Chunks, c.BodyMd)
	}
	s.renderWrite(w, r, http.StatusOK, wp)
}

func (s *Server) editSubmit(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	wp := composerForm(r)
	wp.PostID, wp.TrackTitle = r.PathValue("id"), r.PostFormValue("track_title")
	if r.PostFormValue("action") == "post" {
		reopened, err := s.posts.Update(r.Context(), auth.ActorFrom(r.Context()), wp.PostID, mdContent(wp.Chunks))
		if err == nil {
			next := "/p/" + wp.PostID
			if reopened {
				next += "?reopened=1"
			}
			http.Redirect(w, r, next, http.StatusSeeOther)
			return
		}
		if wp.Error = composerError(err); wp.Error == "" {
			s.fail(w, r, err)
			return
		}
	} else if err := s.composerAction(r, &wp); err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderWrite(w, r, http.StatusOK, wp)
}
