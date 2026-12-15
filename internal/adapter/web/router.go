package web

import (
	"context"
	"net/http"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/api"
	"github.com/orkhan-huseyn/kukijar/internal/adapter/cron"
	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/clubs"
	"github.com/orkhan-huseyn/kukijar/internal/feature/discover"
	"github.com/orkhan-huseyn/kukijar/internal/feature/drafts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/feed"
	"github.com/orkhan-huseyn/kukijar/internal/feature/follows"
	"github.com/orkhan-huseyn/kukijar/internal/feature/media"
	"github.com/orkhan-huseyn/kukijar/internal/feature/notifications"
	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/reactions"
	"github.com/orkhan-huseyn/kukijar/internal/feature/roadmaps"
	"github.com/orkhan-huseyn/kukijar/internal/feature/saves"
	"github.com/orkhan-huseyn/kukijar/internal/feature/sharecard"
	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/feature/trust"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/analytics"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/config"
	applog "github.com/orkhan-huseyn/kukijar/internal/platform/log"
	"github.com/orkhan-huseyn/kukijar/internal/platform/storage"
)

// Deps are wired in main. Auth is nil when GitHub and Google aren't configured (sign-in disabled).
type Deps struct {
	Cfg           config.Config
	Pool          *pgxpool.Pool
	Auth          *auth.Client
	Verifier      *auth.Verifier
	Apple         *auth.Apple // nil without APPLE_BUNDLE_ID: Sign in with Apple is off
	Users         *users.Service
	Tracks        *tracks.Service
	Roadmaps      *roadmaps.Service
	Clubs         *clubs.Service
	Trust         *trust.Service
	Posts         *posts.Service
	Media         *media.Service
	Follows       *follows.Service
	Feed          *feed.Service
	Reactions     *reactions.Service
	Saves         *saves.Service
	Discover      *discover.Service
	Sharecard     *sharecard.Service
	Notifications *notifications.Service
	Drafts        *drafts.Service
	Store         *storage.Client // nil without a database, like the services
}

type Server struct {
	cfg       config.Config
	pool      *pgxpool.Pool
	auth      *auth.Client
	verifier  *auth.Verifier
	users     *users.Service
	tracks    *tracks.Service
	roadmaps  *roadmaps.Service
	clubs     *clubs.Service
	posts     *posts.Service
	media     *media.Service
	follows   *follows.Service
	feed      *feed.Service
	reactions *reactions.Service
	saves     *saves.Service
	discover  *discover.Service
	sharecard *sharecard.Service
	notes     *notifications.Service
	drafts    *drafts.Service
	store     *storage.Client
}

func NewRouter(d Deps) http.Handler {
	s := &Server{cfg: d.Cfg, pool: d.Pool, auth: d.Auth, verifier: d.Verifier, users: d.Users, tracks: d.Tracks, roadmaps: d.Roadmaps, clubs: d.Clubs, posts: d.Posts, media: d.Media,
		follows: d.Follows, feed: d.Feed, reactions: d.Reactions, saves: d.Saves, discover: d.Discover, sharecard: d.Sharecard,
		notes: d.Notifications, drafts: d.Drafts, store: d.Store}
	templates.PostHogKey, templates.PostHogHost = d.Cfg.PostHogKey, d.Cfg.PostHogHost
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.Handle("GET /static/", http.StripPrefix("/static/", staticHandler()))
	if d.Store != nil {
		mux.HandleFunc("GET /media/{path...}", s.mediaFile)
	}
	var prober cron.Prober
	var pruner cron.Pruner
	var jobs []cron.Job
	if d.Users != nil { // a nil *users.Service in the interface would not be nil
		prober, pruner = d.Users, d.Notifications
		jobs = []cron.Job{
			{Name: "clean up drafts", Run: func(ctx context.Context) (int, error) { n, err := d.Drafts.Cleanup(ctx); return int(n), err }},
			{Name: "prune unused pictures", Run: d.Media.PruneImages},
			{Name: "update trust", Run: d.Trust.RunWeek},
			{Name: "open chapters", Run: d.Clubs.OpenToday},
		}
	}
	cron.Register(mux, d.Cfg.CronSecret, prober, pruner, jobs...)
	s.authRoutes(mux)
	s.onboardingRoutes(mux)
	s.inviteRoutes(mux)
	s.myInviteRoutes(mux)
	s.trackRoutes(mux)
	s.roadmapRoutes(mux)
	s.clubRoutes(mux)
	s.writeRoutes(mux)
	s.draftRoutes(mux)
	s.postRoutes(mux)
	mux.HandleFunc("POST /uploads", s.upload)
	s.followRoutes(mux)
	s.socialRoutes(mux)
	s.settingsRoutes(mux)
	s.notificationRoutes(mux)
	mux.HandleFunc("GET /og/p/{file}", s.shareCard)
	mux.HandleFunc("GET /robots.txt", s.robots)
	mux.HandleFunc("GET /sitemap.xml", s.sitemap)
	mux.HandleFunc("GET /BingSiteAuth.xml", bingSiteAuth)
	mux.HandleFunc("GET /rules", s.rules)
	mux.HandleFunc("GET /privacy", s.privacy)
	mux.HandleFunc("GET /explore", s.explore)
	mux.HandleFunc("GET /search", s.search)
	mux.HandleFunc("GET /t/{topic}", s.topicPage)
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("/", s.people)
	pages := analytics.Visitors(withZone(applog.Requests(s.authenticate(s.csrf(s.loadUser(mux))), s.serverError)))
	if d.Users == nil { // no database: no API, as no pages work without one
		return pages
	}
	// The mobile API skips the page middleware: Bearer tokens only, no cookies, so no CSRF.
	root := http.NewServeMux()
	root.Handle("/api/", analytics.Visitors(withZone(applog.Requests(api.New(api.Deps{Cfg: d.Cfg, Verifier: d.Verifier, Apple: d.Apple, Users: d.Users, Tracks: d.Tracks,
		Posts: d.Posts, Media: d.Media, Follows: d.Follows, Feed: d.Feed, Reactions: d.Reactions, Saves: d.Saves,
		Discover: d.Discover, Notifications: d.Notifications}), api.Panic))))
	root.Handle("/", pages)
	return root
}

// withZone reads the viewer's time zone for the daily post allowance: the X-Timezone header (apps) or the
// tz cookie that app.js sets (pages). Without either, days run on UTC.
func withZone(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := r.Header.Get("X-Timezone")
		if c, err := r.Cookie("tz"); name == "" && err == nil {
			name = c.Value
		}
		next.ServeHTTP(w, r.WithContext(posts.WithZone(r.Context(), posts.ZoneOf(name))))
	})
}

// healthz stays cheap; ?db=1 also pings Postgres so the cron checks the database.
// X-App-Version tells the deploy workflow when the new commit is the one answering.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-App-Version", s.cfg.Version)
	if r.URL.Query().Get("db") == "1" {
		if s.pool == nil {
			http.Error(w, "no database", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		var one int
		if err := s.pool.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
			http.Error(w, "db error", http.StatusServiceUnavailable)
			return
		}
	}
	w.Write([]byte("ok"))
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	if s.feed != nil {
		if userFrom(r.Context()) != nil {
			s.feedPage(w, r)
		} else {
			s.homeOut(w, r)
		}
		return
	}
	s.render(w, r, http.StatusOK, templates.Home(s.page(r, "kukijar", "feed")))
}

// homeOut is the signed-out home: everyone's newest kukis, optionally one topic.
func (s *Server) homeOut(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p := s.page(r, "kukijar · Learn and build in public", "feed")
	h := templates.HomePage{Active: r.URL.Query().Get("topic"), Topics: p.Topics}
	items, next, err := s.feed.Public(ctx, h.Active, r.URL.Query().Get("cursor"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	h.Next, h.Cards = next, feedCards(items)
	if err := s.decorate(r, h.Cards); err != nil {
		s.fail(w, r, err)
		return
	}
	p.Canonical = s.cfg.AppURL + "/"
	p.Description = "Short notes from people doing the work: what they learned, built and got wrong. Follow the tracks you care about, not everything they post."
	p.OGImage = s.cfg.AppURL + "/static/img/og-home.png"
	p.Content = true
	s.render(w, r, http.StatusOK, templates.HomeOut(p, h))
}

func (s *Server) rules(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "House rules · kukijar", "rules")
	p.Description = "How kukijar works: tracks, probation, reactions, folding, trust and invites."
	p.Canonical = s.cfg.AppURL + "/rules"
	s.render(w, r, http.StatusOK, templates.Rules(p))
}

func (s *Server) privacy(w http.ResponseWriter, r *http.Request) {
	p := s.page(r, "Privacy · kukijar", "privacy")
	p.Description = "What kukijar collects, what is public, and your choices."
	p.Canonical = s.cfg.AppURL + "/privacy"
	s.render(w, r, http.StatusOK, templates.Privacy(p))
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusNotFound, templates.Message(s.page(r, "Not found · kukijar", ""),
		"We couldn't find that page.", "It may have been moved or deleted."))
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request) {
	if clientGone(r) {
		w.WriteHeader(499) // nginx's "client closed request": keeps the access log line off the 5xx warn level
		return
	}
	s.render(w, r, http.StatusInternalServerError, templates.Message(s.page(r, "Error · kukijar", ""),
		"Something went wrong on our side.", "Please try again in a moment."))
}

func (s *Server) page(r *http.Request, title, active string) templates.Page {
	p := templates.Page{Title: title, Active: active, CSRF: csrfFrom(r.Context())}
	if u := userFrom(r.Context()); u != nil {
		p.Viewer = &templates.Viewer{Handle: u.Handle, Name: u.DisplayName, Color: u.Color, Photo: u.AvatarPath, Theme: u.Theme}
		if s.notes != nil && active != "notifications" {
			var err error
			if p.Viewer.Unread, err = s.notes.HasUnseen(r.Context(), u.ID); err != nil {
				logErr(r, "unread dot", err) // the page still renders, without the dot
			}
		}
		if s.follows != nil {
			var err error
			if p.Followed, err = s.follows.Followed(r.Context(), auth.ActorFrom(r.Context())); err != nil {
				logErr(r, "right column", err) // the page still renders, without the list
			}
		}
		switch r.URL.Path {
		case "/", "/explore", "/reads", "/notifications", "/saved", "/drafts", "/@" + u.Handle:
			p.Root = true
		}
	} else if s.discover != nil {
		var err error
		if p.Topics, err = s.discover.TopTopics(r.Context(), 5); err != nil {
			logErr(r, "right column", err)
		}
	}
	return p
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		logErr(r, "render", err)
	}
}
