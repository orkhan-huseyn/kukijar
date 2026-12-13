package web

import (
	"net/http"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/sharecard"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
)

func (s *Server) postRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /p/{id}", s.postPage)
	mux.HandleFunc("GET /p/{id}/delete", s.postDeleteForm)
	mux.HandleFunc("POST /p/{id}/delete", s.postDelete)
	mux.HandleFunc("POST /p/{id}/restore", s.postRestore)
}

// ownPost loads the viewer's own kuki; anyone else gets a 404.
func (s *Server) ownPost(w http.ResponseWriter, r *http.Request) (*posts.Thread, bool) {
	if !s.requireUser(w, r) {
		return nil, false
	}
	t, err := s.posts.Get(r.Context(), r.PathValue("id"))
	if err == nil && t.Post.AuthorID != auth.ActorFrom(r.Context()).UserID {
		err = apperr.ErrNotFound
	}
	if err != nil {
		s.fail(w, r, err)
		return nil, false
	}
	return t, true
}

// postDeleteForm asks before deleting, for browsers without JavaScript; the kuki page uses a dialog.
func (s *Server) postDeleteForm(w http.ResponseWriter, r *http.Request) {
	if t, ok := s.ownPost(w, r); ok {
		s.render(w, r, http.StatusOK, templates.PostDelete(s.page(r, "Delete kuki · kukijar", ""), t))
	}
}

// postDelete answers with the Undo card itself, not a redirect: once the author leaves it, Undo is gone.
func (s *Server) postDelete(w http.ResponseWriter, r *http.Request) {
	t, ok := s.ownPost(w, r)
	if !ok {
		return
	}
	if err := s.posts.Delete(r.Context(), auth.ActorFrom(r.Context()), t.Post.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	t.Total-- // the track card beside it counts what's left
	s.render(w, r, http.StatusOK, templates.PostDeleted(s.page(r, "Kuki deleted · kukijar", ""), t))
}

func (s *Server) postRestore(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	if err := s.posts.Restore(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/p/"+r.PathValue("id"), http.StatusSeeOther) // the ULID URL redirects to the slug
}

func (s *Server) postPage(w http.ResponseWriter, r *http.Request) {
	t, err := s.posts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.PathValue("id") != t.Post.Slug { // found by ULID (edit, react and save links use it): show the slug URL
		u := *r.URL
		u.Path = "/p/" + t.Post.Slug
		http.Redirect(w, r, u.RequestURI(), http.StatusMovedPermanently)
		return
	}
	s.posts.Opened(r.Context(), auth.ActorFrom(r.Context()), t)
	label := posts.Label(t.Post.Title, t.Chunks[0].BodyHtml, 70)
	p := s.page(r, label+" · "+t.Author.DisplayName+" · kukijar", "")
	p.Content = true
	p.Description = markdown.Excerpt(t.Chunks[0].BodyHtml, 200)
	p.Canonical = s.cfg.AppURL + "/p/" + t.Post.Slug
	p.OGType = "article"
	p.NoIndex = t.Post.Folded || t.Author.Probation // as the public feed and sitemap
	p.RSS = s.cfg.AppURL + "/@" + t.Author.Handle + "/" + t.Track.Slug + "/rss.xml"
	p.OGImage = s.cfg.AppURL + "/og/p/" + t.Post.ID + ".png?v=" + sharecard.Version(t.Post.UpdatedAt, t.Author.ProfileUpdatedAt)
	st, err := s.follows.Of(r.Context(), auth.ActorFrom(r.Context()), t.Post.AuthorID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	me := userFrom(r.Context())
	soc, err := s.social(r, t.Post.ID, me != nil && me.ID == t.Post.AuthorID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.URL.Query().Get("slop") == "1" { // no-JS fallback: Slop was picked without a reason
		soc.SlopOpen, soc.Error = true, "Say in a few words why this is slop"
	}
	soc.Primary, soc.Next, soc.ShareURL = true, "/p/"+t.Post.Slug, p.Canonical
	var fold templates.PostFold
	if me != nil && me.ID == t.Post.AuthorID {
		// shortcut: newest 500 reactions only; page from the server if a kuki ever gets more
		rx, err := s.reactions.WhoReacted(r.Context(), auth.ActorFrom(r.Context()), t.Post.ID, 500)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		soc.Reactors, soc.Excerpt = &rx, posts.Label(t.Post.Title, t.Chunks[0].BodyHtml, 60)
		fold.Reopened = r.URL.Query().Get("reopened") == "1"
		if t.Post.Folded {
			if fold.Reasons, err = s.reactions.SlopReasons(r.Context(), auth.ActorFrom(r.Context()), t.Post.ID); err != nil {
				s.fail(w, r, err)
				return
			}
		}
	}
	s.render(w, r, http.StatusOK, templates.Post(p, t, st.Follows(t.Track.ID), soc, fold))
}
