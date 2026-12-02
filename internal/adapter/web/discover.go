package web

import (
	"net/http"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/feature/discover"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

// explore serves /explore: sorted tracks, or search results when ?q= is set.
func (s *Server) explore(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if q != "" {
		res, err := s.discover.Search(r.Context(), q)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		p := s.page(r, q+" · Search · kukilog", "explore")
		p.Query = q
		s.render(w, r, http.StatusOK, templates.Search(p, q, res))
		return
	}
	s.exploreList(w, r, nil, "/explore", "Explore · kukilog")
}

// topicPage serves /t/{topic}: Explore limited to one topic.
func (s *Server) topicPage(w http.ResponseWriter, r *http.Request) {
	t, err := s.discover.Topic(r.Context(), r.PathValue("topic"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.exploreList(w, r, t, "/t/"+t.Slug, t.Name+" · kukilog")
}

func (s *Server) exploreList(w http.ResponseWriter, r *http.Request, topic *discover.Topic, base, title string) {
	ep := templates.ExplorePage{Sort: r.URL.Query().Get("sort"), Topic: topic, Base: base}
	if ep.Sort == "" {
		ep.Sort = discover.Sorts[0]
	}
	slug := ""
	if topic != nil {
		slug = topic.Slug
	}
	var err error
	if ep.Rows, err = s.discover.Explore(r.Context(), auth.ActorFrom(r.Context()), ep.Sort, slug); err != nil {
		s.fail(w, r, err)
		return
	}
	if me := userFrom(r.Context()); me != nil {
		ep.MyID = me.ID
	}
	p := s.page(r, title, "explore")
	p.Canonical = s.cfg.AppURL + r.URL.Path // "/" when this is the signed-out home
	p.Description = "Follow what people learn, not everything they post."
	if topic != nil {
		p.Description = "People learning " + topic.Name + " in public on kukilog."
	}
	s.render(w, r, http.StatusOK, templates.Explore(p, ep))
}
