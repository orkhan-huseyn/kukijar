package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

func (s *Server) trackRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /tracks/new", s.newTrackForm)
	mux.HandleFunc("GET /tracks/slug", s.trackSlug)
	mux.HandleFunc("POST /tracks", s.createTrack)
	mux.HandleFunc("POST /tracks/{id}/status", s.trackStatus)
	mux.HandleFunc("GET /tracks/{id}/edit", s.editTrackForm)
	mux.HandleFunc("POST /tracks/{id}/edit", s.updateTrack)
}

// people serves /@handle and /@handle/track. Go's mux can't match "@" inside a segment, so the
// catch-all route sends paths here.
func (s *Server) people(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 3 && parts[2] == "rss.xml" && r.Method == http.MethodGet && strings.HasPrefix(parts[0], "@") && s.users != nil {
		s.trackRSS(w, r, parts[0][1:], parts[1])
		return
	}
	roadmap := len(parts) == 3 && parts[2] == "roadmap"
	if r.Method != http.MethodGet || !strings.HasPrefix(parts[0], "@") || (len(parts) > 2 && !roadmap) || s.users == nil {
		s.notFound(w, r)
		return
	}
	if len(parts) == 1 {
		s.profile(w, r, parts[0][1:], "")
		return
	}
	s.trackPage(w, r, parts[0][1:], parts[1], roadmap)
}

// profile renders /@handle; tab "saved" or "drafts" shows the viewer's own tab (/saved, /drafts).
func (s *Server) profile(w http.ResponseWriter, r *http.Request, handle, tab string) {
	u, err := s.users.ByHandle(r.Context(), handle)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	pr := templates.ProfilePage{User: *u}
	if me := userFrom(r.Context()); me != nil && me.ID == u.ID {
		pr.IsMe = true
	}
	if u.InvitedBy != nil {
		if pr.InvitedBy, err = s.users.Get(r.Context(), *u.InvitedBy); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if pr.Tracks, err = s.tracks.ByOwner(r.Context(), u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	if pr.Follow, err = s.follows.Of(r.Context(), auth.ActorFrom(r.Context()), u.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	active := ""
	if pr.IsMe {
		active = "me"
		if pr.PostsLeft, pr.PostsLimit, err = s.posts.Allowance(r.Context(), auth.ActorFrom(r.Context())); err != nil {
			s.fail(w, r, err)
			return
		}
		if u.Probation {
			if pr.Probation, err = s.users.Probation(r.Context(), u.ID); err != nil {
				s.fail(w, r, err)
				return
			}
		}
		switch tab {
		case "drafts":
			pr.Tab = "drafts"
			if pr.Drafts, err = s.drafts.List(r.Context(), auth.ActorFrom(r.Context())); err != nil {
				s.fail(w, r, err)
				return
			}
			pr.Deleted = r.URL.Query().Get("deleted")
		case "saved":
			active, pr.Tab = "saved", "saved"
			items, next, err := s.feed.Saved(r.Context(), auth.ActorFrom(r.Context()), r.URL.Query().Get("cursor"))
			if err != nil {
				s.fail(w, r, err)
				return
			}
			pr.Saved, pr.Next = feedCards(items), next
			if err := s.decorate(r, pr.Saved); err != nil {
				s.fail(w, r, err)
				return
			}
		}
	}
	p := s.page(r, u.DisplayName+" (@"+u.Handle+") · kukijar", active)
	p.Content = pr.Tab != ""
	p.Description = u.DisplayName + " is learning in public on kukijar."
	p.Canonical = s.cfg.AppURL + "/@" + u.Handle
	p.NoIndex = u.Probation || len(pr.Tracks) == 0 // as the sitemap: readers' and probation profiles stay out
	if pr.Tab == "drafts" {
		w.Header().Set("Cache-Control", "no-store")
	}
	s.render(w, r, http.StatusOK, templates.Profile(p, pr))
}

// trackPage renders a track's Kukis tab, or its Roadmap tab when roadmap is true.
func (s *Server) trackPage(w http.ResponseWriter, r *http.Request, handle, slug string, roadmap bool) {
	t, err := s.tracks.BySlug(r.Context(), handle, slug)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	owner, err := s.users.Get(r.Context(), t.OwnerID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tp := templates.TrackPage{Track: *t, OwnerName: owner.DisplayName, OwnerHandle: owner.Handle,
		OwnerColor: owner.Color, OwnerPhoto: owner.AvatarPath, RoadmapTab: roadmap}
	me := userFrom(r.Context())
	isOwner := me != nil && me.ID == owner.ID
	if t.Club {
		if tp.Club, err = s.clubs.OfTrack(r.Context(), t.ID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	var cards []posts.Card
	if roadmap {
		err = s.loadRoadmap(r, &tp)
	} else {
		cards, tp.Next, err = s.posts.ByTrack(r.Context(), t.ID, r.URL.Query().Get("cursor"))
		if err == nil && !isOwner { // the owner always sees the tab, to make a roadmap
			tp.HasRoadmap, err = s.roadmaps.Exists(r.Context(), t.ID)
		}
	}
	if err == nil && roadmap && tp.Roadmap == nil && !isOwner {
		err = apperr.ErrNotFound // readers get no empty Roadmap tab
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if isOwner {
		tp.IsOwner = true
		tp.Saved = r.URL.Query().Get("saved") == "1"
		if err := s.loadFollowers(r, &tp); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	st, err := s.follows.Of(r.Context(), auth.ActorFrom(r.Context()), owner.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tp.Following = st.Follows(t.ID)
	for _, c := range cards {
		tp.Cards = append(tp.Cards, cardView(c, t.Title, tp.TrackURL()))
	}
	if err := s.decorate(r, tp.Cards); err != nil {
		s.fail(w, r, err)
		return
	}
	title, canonical := t.Title+" · "+owner.DisplayName+" · kukijar", tp.TrackURL()
	if roadmap {
		title, canonical = "Roadmap · "+title, canonical+"/roadmap"
	}
	p := s.page(r, title, "")
	p.Content, p.Description, p.Canonical = true, t.Description, s.cfg.AppURL+canonical
	p.RSS = s.cfg.AppURL + tp.TrackURL() + "/rss.xml"
	p.NoIndex = owner.Probation
	s.render(w, r, http.StatusOK, templates.Track(p, tp))
}

// loadRoadmap fills the Roadmap tab: the roadmap, or nothing when the track has none, and each step's kukis.
func (s *Server) loadRoadmap(r *http.Request, tp *templates.TrackPage) error {
	rm, err := s.roadmaps.Get(r.Context(), tp.Track.ID)
	if errors.Is(err, apperr.ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	byStep, err := s.posts.ByStep(r.Context(), tp.Track.ID)
	tp.Roadmap, tp.HasRoadmap, tp.StepCards = rm, true, map[string][]templates.Card{}
	for id, cards := range byStep {
		for _, c := range cards {
			tp.StepCards[id] = append(tp.StepCards[id], cardView(c, tp.Track.Title, tp.TrackURL()))
		}
	}
	return err
}

// loadFollowers fills the owner's followers list; ?followers opens it. Search, filters and
// "Show more" run in the browser over this one list.
func (s *Server) loadFollowers(r *http.Request, tp *templates.TrackPage) error {
	tp.FollowersOpen = r.URL.Query().Has("followers")
	var err error
	// shortcut: newest 500 only; page from the server if a track ever gets more followers than that
	tp.Followers, err = s.follows.TrackFollowers(r.Context(), auth.ActorFrom(r.Context()), tp.Track.OwnerID, tp.Track.ID, 500)
	return err
}

func cardView(c posts.Card, trackTitle, trackURL string) templates.Card {
	return templates.Card{ID: c.Post.ID, URL: "/p/" + c.Post.Slug, Title: c.Post.Title, AuthorName: c.Author.DisplayName, AuthorHandle: c.Author.Handle,
		AuthorColor: c.Author.Color, AuthorPhoto: c.Author.AvatarPath, TrackTitle: trackTitle, TrackURL: trackURL, At: c.Post.CreatedAt, HTML: c.FirstHTML, Folded: c.Post.Folded}
}

func (s *Server) newTrackForm(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	// After creating, /tracks/new?created=<slug> shows the "Track created" card.
	if slug := r.URL.Query().Get("created"); slug != "" {
		t, err := s.tracks.BySlug(r.Context(), userFrom(r.Context()).Handle, slug)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.render(w, r, http.StatusOK, templates.NewTrack(s.page(r, "Track created · kukijar", ""), templates.TrackForm{
			Title: t.Title, Slug: t.Slug, Description: t.Description, Topics: t.Topics, CreatedID: t.ID}))
		return
	}
	s.renderTrackForm(w, r, http.StatusOK, templates.TrackForm{Next: safeNext(r.URL.Query().Get("next"))})
}

func (s *Server) renderTrackForm(w http.ResponseWriter, r *http.Request, status int, f templates.TrackForm) {
	mine, err := s.tracks.ByOwner(r.Context(), userFrom(r.Context()).ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f.First = len(mine) == 0 && f.EditID == ""
	title := "New track · kukijar"
	if f.EditID != "" {
		title = "Edit track · kukijar"
		for _, t := range mine {
			if t.ID == f.EditID {
				f.Weeks, f.RecentPosts = t.Weeks, t.RecentPosts
			}
		}
	}
	if f.Known, err = s.discover.TopTopics(r.Context(), 200); err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, status, templates.NewTrack(s.page(r, title, ""), f))
}

// trackSlug is the htmx check under the Link field.
func (s *Server) trackSlug(w http.ResponseWriter, r *http.Request) {
	me := userFrom(r.Context())
	if me == nil {
		s.notFound(w, r)
		return
	}
	slug, msg := r.URL.Query().Get("slug"), ""
	if slug != "" {
		var ve *apperr.ValidationError
		if err := s.tracks.CheckSlug(r.Context(), me.ID, slug); errors.As(err, &ve) {
			msg = ve.Msg
		} else if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	s.render(w, r, http.StatusOK, templates.SlugMsg(slug, msg))
}

func (s *Server) createTrack(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	f := templates.TrackForm{Title: r.PostFormValue("title"), Slug: r.PostFormValue("slug"), Description: r.PostFormValue("description"),
		Topics: r.PostFormValue("topics"), Next: r.PostFormValue("next")}
	var topics []string
	if strings.TrimSpace(f.Topics) != "" {
		topics = strings.Split(f.Topics, ",")
	}
	t, err := s.tracks.Create(r.Context(), auth.ActorFrom(r.Context()),
		tracks.CreateInput{Title: f.Title, Slug: f.Slug, Description: f.Description, Topics: topics})
	var ve *apperr.ValidationError
	if errors.As(err, &ve) {
		f.Errors = map[string]string{ve.Field: ve.Msg}
		s.renderTrackForm(w, r, http.StatusUnprocessableEntity, f)
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	if f.Next == "/write" {
		http.Redirect(w, r, "/write?track="+t.ID, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/tracks/new?created="+t.Slug, http.StatusSeeOther)
}

// editTrackForm is the New track page with the owner's track filled in; ?saved=1 shows "Changes saved".
func (s *Server) editTrackForm(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	t, err := s.tracks.Editable(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f := templates.TrackForm{Title: t.Title, Slug: t.Slug, Description: t.Description, Topics: strings.ReplaceAll(t.Topics, ", ", ","),
		EditID: t.ID, EditTitle: t.Title, Status: t.Status, Saved: r.URL.Query().Get("saved") == "1"}
	s.renderTrackForm(w, r, http.StatusOK, f)
}

func (s *Server) updateTrack(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	actor := auth.ActorFrom(r.Context())
	t, err := s.tracks.Owned(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f := templates.TrackForm{Title: r.PostFormValue("title"), Slug: t.Slug, Description: r.PostFormValue("description"),
		Topics: r.PostFormValue("topics"), EditID: t.ID, EditTitle: t.Title, Status: t.Status}
	var topics []string
	if strings.TrimSpace(f.Topics) != "" {
		topics = strings.Split(f.Topics, ",")
	}
	err = s.tracks.Update(r.Context(), actor, t.ID, tracks.CreateInput{Title: f.Title, Description: f.Description, Topics: topics})
	var ve *apperr.ValidationError
	if errors.As(err, &ve) {
		f.Errors = map[string]string{ve.Field: ve.Msg}
		s.renderTrackForm(w, r, http.StatusUnprocessableEntity, f)
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/tracks/"+t.ID+"/edit?saved=1", http.StatusSeeOther)
}

func (s *Server) trackStatus(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	err := s.tracks.SetStatus(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id"), r.PostFormValue("status"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, safeNext(r.PostFormValue("next")), http.StatusSeeOther)
}
