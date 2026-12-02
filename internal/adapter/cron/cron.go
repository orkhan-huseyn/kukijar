// Package cron exposes scheduled jobs as authenticated endpoints, called daily by GitHub Actions.
package cron

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
)

func Register(mux *http.ServeMux, secret string) {
	mux.HandleFunc("POST /internal/cron/daily", func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Cron-Secret")
		if secret == "" || subtle.ConstantTimeCompare([]byte(got), []byte(secret)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		// Daily jobs (trust update, invite grants) are added with their features.
		slog.Info("cron daily ran")
		w.WriteHeader(http.StatusNoContent)
	})
}
