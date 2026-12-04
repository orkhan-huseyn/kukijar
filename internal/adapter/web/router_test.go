package web

import (
	"net/http/httptest"
	"testing"

	"github.com/orkhan-huseyn/kukilog/internal/platform/config"
)

func TestHealthz(t *testing.T) {
	h := NewRouter(Deps{Cfg: config.Config{AppURL: "http://x"}})
	for path, want := range map[string]int{"/healthz": 200, "/healthz?db=1": 503} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("%s: got %d, want %d", path, rec.Code, want)
		}
	}
}

func TestPages(t *testing.T) {
	h := NewRouter(Deps{Cfg: config.Config{AppURL: "http://x"}})
	for path, want := range map[string]int{"/": 200, "/rules": 200, "/privacy": 200, "/nope": 404, "/static/css/app.css": 200} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("%s: got %d, want %d", path, rec.Code, want)
		}
	}
}

func TestCronNeedsSecret(t *testing.T) {
	h := NewRouter(Deps{Cfg: config.Config{AppURL: "http://x", CronSecret: "s3cret"}})
	for secret, want := range map[string]int{"": 403, "wrong": 403, "s3cret": 204} {
		req := httptest.NewRequest("POST", "/internal/cron/daily", nil)
		req.Header.Set("X-Cron-Secret", secret)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("secret %q: got %d, want %d", secret, rec.Code, want)
		}
	}
}
