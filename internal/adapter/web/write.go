package web

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/feature/posts"
	"github.com/orkhan-huseyn/kukilog/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

func (s *Server) writeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /write", s.writeForm)
	mux.HandleFunc("POST /write", s.writeSubmit)
	mux.HandleFunc("POST /write/preview", s.writePreview)
}

func (s *Server) writeForm(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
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
	r.ParseForm()
	wp := templates.WritePage{TrackID: r.PostFormValue("track"), Chunks: r.PostForm["chunk"]}
	if wp.TrackID == "new" {
		http.Redirect(w, r, "/tracks/new?next=/write", http.StatusSeeOther)
		return
	}
	if len(wp.Chunks) == 0 {
		wp.Chunks = []string{""}
	}
	action := r.PostFormValue("action")
	op, idx, _ := strings.Cut(action, "-")
	i, _ := strconv.Atoi(idx)
	inRange := i >= 0 && i < len(wp.Chunks)
	switch {
	case action == "post":
		id, err := s.posts.Create(r.Context(), auth.ActorFrom(r.Context()), posts.CreateInput{TrackID: wp.TrackID, Chunks: wp.Chunks})
		var ve *apperr.ValidationError
		switch {
		case err == nil:
			http.Redirect(w, r, "/p/"+id, http.StatusSeeOther)
			return
		case errors.As(err, &ve):
			wp.Error = ve.Msg
		case errors.Is(err, apperr.ErrRateLimited):
			wp.Error = "You’ve used today’s posts. Your draft is still here; post it tomorrow."
		default:
			s.fail(w, r, err)
			return
		}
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
			s.fail(w, r, err)
			return
		}
		wp.Preview = append([]string{}, html...)
	}
	s.renderWrite(w, r, http.StatusOK, wp)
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
	p := s.page(r, "Write · kukilog", "")
	p.Content = true
	s.render(w, r, status, templates.Write(p, wp))
}

type trackRow = tracks.ListTracksByOwnerRow
