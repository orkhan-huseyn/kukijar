package web

import (
	"net/http"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/feature/feed"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

// feedPage is the signed-in home: posts from followed tracks, newest first.
func (s *Server) feedPage(w http.ResponseWriter, r *http.Request) {
	ctx, actor, me := r.Context(), auth.ActorFrom(r.Context()), userFrom(r.Context())
	f := templates.FeedPage{Active: r.URL.Query().Get("track")}
	var err error
	if f.Followed, err = s.follows.Followed(ctx, actor); err != nil {
		s.fail(w, r, err)
		return
	}
	if f.Prompts, err = s.follows.Prompts(ctx, actor); err != nil {
		s.fail(w, r, err)
		return
	}
	items, next, err := s.feed.Page(ctx, actor, f.Active, r.URL.Query().Get("cursor"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f.Next, f.Cards = next, feedCards(items)
	if err := s.decorate(r, f.Cards); err != nil {
		s.fail(w, r, err)
		return
	}
	// Suggestions only for the unfiltered feed; a single empty track gets its own message.
	if len(f.Cards) == 0 && f.Active == "" {
		recent, err := s.tracks.Recent(ctx, me.ID, 6)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		followed := map[string]bool{}
		for _, t := range f.Followed {
			followed[t.ID] = true
		}
		for _, t := range recent {
			if !followed[t.ID] {
				f.Suggested = append(f.Suggested, t)
			}
		}
	}
	p := s.page(r, "Feed · kukijar", "feed")
	p.Content = true
	s.render(w, r, http.StatusOK, templates.Feed(p, f))
}

func (s *Server) followingPage(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	list, err := s.follows.Followed(r.Context(), auth.ActorFrom(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.Following(s.page(r, "What you follow · kukijar", ""), list))
}

func feedCards(items []feed.Item) []templates.Card {
	var cards []templates.Card
	for _, it := range items {
		cards = append(cards, templates.Card{ID: it.Post.ID, AuthorName: it.Author.DisplayName, AuthorHandle: it.Author.Handle,
			AuthorColor: it.Author.Color, AuthorPhoto: it.Author.AvatarPath, TrackTitle: it.TrackTitle, TrackURL: "/@" + it.Author.Handle + "/" + it.TrackSlug,
			At: it.Post.CreatedAt, HTML: it.FirstHTML, Folded: it.Post.Folded, SavedAt: it.SavedAt})
	}
	return cards
}
