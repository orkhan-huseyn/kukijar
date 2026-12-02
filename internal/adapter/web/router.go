package web

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/a-h/templ"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/cron"
	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/feature/users"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	"github.com/orkhan-huseyn/kukilog/internal/platform/config"
	applog "github.com/orkhan-huseyn/kukilog/internal/platform/log"
)

// Deps are wired in main. Auth and Verifier are nil when Supabase isn't configured (sign-in disabled).
type Deps struct {
	Cfg      config.Config
	Pool     *pgxpool.Pool
	Auth     *auth.Client
	Verifier *auth.Verifier
	Users    *users.Service
}

type Server struct {
	cfg      config.Config
	pool     *pgxpool.Pool
	auth     *auth.Client
	verifier *auth.Verifier
	users    *users.Service
}

func NewRouter(d Deps) http.Handler {
	s := &Server{cfg: d.Cfg, pool: d.Pool, auth: d.Auth, verifier: d.Verifier, users: d.Users}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.Handle("GET /static/", http.StripPrefix("/static/", staticHandler()))
	cron.Register(mux, d.Cfg.CronSecret)
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("/", s.notFound)
	return applog.Requests(s.authenticate(s.csrf(s.loadUser(mux))), s.serverError)
}

// healthz stays cheap; ?db=1 also pings Postgres so the daily cron keeps Supabase awake.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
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
	s.render(w, r, http.StatusOK, templates.Home(s.page("kukilog", "feed")))
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusNotFound, templates.Message(s.page("Not found · kukilog", ""),
		"We couldn't find that page.", "It may have been moved or deleted."))
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request) {
	s.render(w, r, http.StatusInternalServerError, templates.Message(s.page("Error · kukilog", ""),
		"Something went wrong on our side.", "Please try again in a moment."))
}

func (s *Server) page(title, active string) templates.Page {
	return templates.Page{Title: title, Active: active}
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := c.Render(r.Context(), w); err != nil {
		slog.Error("render", "err", err, "path", r.URL.Path)
	}
}
