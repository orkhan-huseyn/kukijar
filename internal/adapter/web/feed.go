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
	if me.CanPost {
		if f.MyTracks, err = s.tracks.ByOwner(ctx, me.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if len(f.Cards) == 0 {
		if f.Suggested, err = s.tracks.Recent(ctx, me.ID, 6); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	p := s.page(r, "Feed · kukilog", "feed")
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
	s.render(w, r, http.StatusOK, templates.Following(s.page(r, "What you follow · kukilog", ""), list))
}

func feedCards(items []feed.Item) []templates.Card {
	var cards []templates.Card
	for _, it := range items {
		cards = append(cards, templates.Card{ID: it.Post.ID, AuthorName: it.Author.DisplayName, AuthorHandle: it.Author.Handle,
			AuthorColor: it.Author.Color, AuthorPhoto: it.Author.AvatarUrl, TrackTitle: it.TrackTitle, TrackURL: "/@" + it.Author.Handle + "/" + it.TrackSlug,
			At: it.Post.CreatedAt, HTML: it.FirstHTML, Folded: it.Post.Folded})
	}
	return cards
}

// latestPage is the signed-out home: everyone's newest posts, until Explore arrives.
func (s *Server) latestPage(w http.ResponseWriter, r *http.Request) {
	items, next, err := s.feed.Latest(r.Context(), r.URL.Query().Get("cursor"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cards := feedCards(items)
	if err := s.decorate(r, cards); err != nil {
		s.fail(w, r, err)
		return
	}
	p := s.page(r, "kukilog · follow what people learn", "feed")
	p.Content, p.Canonical = true, s.cfg.AppURL+"/"
	p.Description = "Follow what people learn, not everything they post."
	s.render(w, r, http.StatusOK, templates.Home(p, cards, next))
}
