package web

import (
	"net/http"

	"github.com/orkhan-huseyn/kukilog/internal/feature/follows"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

func (s *Server) followRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /following", s.followingPage)
	mux.HandleFunc("POST /follows", s.setFollows)
	mux.HandleFunc("POST /follows/track", s.toggleTrack)
	mux.HandleFunc("POST /follow-prompts/{track}/{answer}", s.answerPrompt)
}

// setFollows saves the profile picker: all tracks, selected tracks, or none.
func (s *Server) setFollows(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	r.ParseForm()
	st := follows.State{All: r.PostFormValue("mode") == "all"}
	if r.PostFormValue("mode") == "selected" {
		st.Tracks = r.PostForm["track"]
	}
	if err := s.follows.Set(r.Context(), auth.ActorFrom(r.Context()), r.PostFormValue("author"), st); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, safeNext(r.PostFormValue("next")), http.StatusSeeOther)
}

func (s *Server) toggleTrack(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	err := s.follows.Toggle(r.Context(), auth.ActorFrom(r.Context()), r.PostFormValue("track"), r.PostFormValue("follow") == "1")
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, safeNext(r.PostFormValue("next")), http.StatusSeeOther)
}

func (s *Server) answerPrompt(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	add := r.PathValue("answer") == "accept"
	if !add && r.PathValue("answer") != "dismiss" {
		s.notFound(w, r)
		return
	}
	if err := s.follows.AnswerPrompt(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("track"), add); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, safeNext(r.PostFormValue("next")), http.StatusSeeOther)
}
