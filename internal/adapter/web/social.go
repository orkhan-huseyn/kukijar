package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

func (s *Server) socialRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /p/{id}/react", s.react)
	mux.HandleFunc("POST /p/{id}/save", s.save)
	mux.HandleFunc("GET /saved", s.savedPage)
}

// decorate fills each card's reactions and saved state in two queries.
func (s *Server) decorate(r *http.Request, cards []templates.Card) error {
	ids := make([]string, len(cards))
	for i, c := range cards {
		ids[i] = c.ID
	}
	socials, err := s.socials(r, ids)
	if err != nil {
		return err
	}
	me := userFrom(r.Context())
	for i := range cards {
		cards[i].Social = socials[i]
		cards[i].Social.Next = r.URL.RequestURI()
		cards[i].Social.ShareURL = s.cfg.AppURL + cards[i].URL
		cards[i].Social.Own = me != nil && me.Handle == cards[i].AuthorHandle
	}
	return nil
}

func (s *Server) socials(r *http.Request, ids []string) ([]templates.Social, error) {
	actor := auth.ActorFrom(r.Context())
	sums, err := s.reactions.Summaries(r.Context(), actor, ids)
	if err != nil {
		return nil, err
	}
	saved, err := s.saves.Among(r.Context(), actor, ids)
	if err != nil {
		return nil, err
	}
	out := make([]templates.Social, len(ids))
	for i, id := range ids {
		out[i] = templates.Social{PostID: id, Reactions: sums[id], Saved: saved[id]}
	}
	return out, nil
}

// social is one post's footer state; own marks the viewer's own post.
func (s *Server) social(r *http.Request, id string, own bool) (templates.Social, error) {
	list, err := s.socials(r, []string{id})
	if err != nil {
		return templates.Social{}, err
	}
	list[0].Own = own
	return list[0], nil
}

func isHTMX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

func (s *Server) react(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	id, kind, next := r.PathValue("id"), r.PostFormValue("kind"), safeNext(r.PostFormValue("next"))
	actor := auth.ActorFrom(r.Context())
	var err error
	if kind == "remove" {
		err = s.reactions.Remove(r.Context(), actor, id)
	} else {
		err = s.reactions.React(r.Context(), actor, id, kind, r.PostFormValue("reason"))
	}
	var ve *apperr.ValidationError
	if err != nil && !errors.As(err, &ve) {
		s.fail(w, r, err)
		return
	}
	if !isHTMX(r) {
		if ve != nil && ve.Field == "reason" {
			http.Redirect(w, r, "/p/"+id+"?slop=1#react", http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	soc, err := s.social(r, id, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	soc.Next = next
	if ve != nil {
		soc.Error, soc.SlopOpen = ve.Msg, ve.Field == "reason"
	}
	s.render(w, r, http.StatusOK, templates.ReactBar(s.page(r, "", ""), soc))
}

func (s *Server) save(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	id, on := r.PathValue("id"), r.PostFormValue("on") == "1"
	if err := s.saves.Set(r.Context(), auth.ActorFrom(r.Context()), id, on); err != nil {
		s.fail(w, r, err)
		return
	}
	if !isHTMX(r) {
		http.Redirect(w, r, safeNext(r.PostFormValue("next")), http.StatusSeeOther)
		return
	}
	soc := templates.Social{PostID: id, Saved: on, Next: safeNext(r.PostFormValue("next"))}
	s.render(w, r, http.StatusOK, templates.SaveButton(s.page(r, "", ""), soc))
}

func (s *Server) savedPage(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	s.profile(w, r, userFrom(r.Context()).Handle, "saved")
}

// shareCard serves /og/p/{id}.png. Post pages link it with ?v=, which changes whenever the card would,
// so those URLs can be cached for good; the bare URL (Download share card) is cached briefly.
func (s *Server) shareCard(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutSuffix(r.PathValue("file"), ".png")
	if !ok || s.sharecard == nil {
		s.notFound(w, r)
		return
	}
	png, err := s.sharecard.PNG(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	if r.URL.Query().Get("v") != "" {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	w.Write(png)
}
