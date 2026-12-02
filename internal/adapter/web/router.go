package web

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orkhan-huseyn/kukilog/internal/platform/config"
	applog "github.com/orkhan-huseyn/kukilog/internal/platform/log"
)

type Server struct {
	cfg  config.Config
	pool *pgxpool.Pool
}

func NewRouter(cfg config.Config, pool *pgxpool.Pool) http.Handler {
	s := &Server{cfg: cfg, pool: pool}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	return applog.Requests(mux, s.serverError)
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

func (s *Server) serverError(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "Something went wrong on our side. Please try again.", http.StatusInternalServerError)
}
