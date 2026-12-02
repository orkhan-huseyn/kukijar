package web

import (
	"net/http"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	"github.com/orkhan-huseyn/kukilog/internal/platform/markdown"
)

func (s *Server) postRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /p/{id}", s.postPage)
}

func (s *Server) postPage(w http.ResponseWriter, r *http.Request) {
	t, err := s.posts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	excerpt := markdown.Excerpt(t.Chunks[0].BodyHtml, 70)
	p := s.page(r, excerpt+" · "+t.Author.DisplayName+" · kukilog", "")
	p.Content = true
	p.Description = markdown.Excerpt(t.Chunks[0].BodyHtml, 200)
	p.Canonical = s.cfg.AppURL + "/p/" + t.Post.ID
	st, err := s.follows.Of(r.Context(), auth.ActorFrom(r.Context()), t.Post.AuthorID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.Post(p, t, st.Follows(t.Track.ID)))
}
