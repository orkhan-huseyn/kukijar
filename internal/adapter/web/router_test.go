package web

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukijar/internal/platform/config"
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

func TestSearchNeedsSignIn(t *testing.T) {
	h := NewRouter(Deps{Cfg: config.Config{AppURL: "http://x"}})
	for path, loc := range map[string]string{
		"/search?q=go":  "/login?next=%2Fsearch%3Fq%3Dgo",
		"/explore?q=go": "/search?q=go", // old links move to /search
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if got := rec.Header().Get("Location"); got != loc {
			t.Errorf("%s: got %d %q, want %q", path, rec.Code, got, loc)
		}
	}
}

func TestServerErrorSkipsClosedClient(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rec := httptest.NewRecorder()
	(&Server{}).serverError(rec, httptest.NewRequest("GET", "/", nil).WithContext(ctx))
	if rec.Code != 499 || rec.Body.Len() != 0 {
		t.Fatalf("got %d with %d body bytes, want 499 and no page", rec.Code, rec.Body.Len())
	}
}

func TestRobotsAndSitemap(t *testing.T) {
	h := NewRouter(Deps{Cfg: config.Config{AppURL: "http://x"}})
	for path, want := range map[string]string{
		"/robots.txt":       "Sitemap: http://x/sitemap.xml",
		"/sitemap.xml":      "<loc>http://x/rules</loc>",
		"/BingSiteAuth.xml": "<user>07D581470670AB053CA0FD7C8D1763C1</user>",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/nope", nil))
	if !strings.Contains(rec.Body.String(), `<meta name="robots" content="noindex">`) {
		t.Error("a page without a canonical URL should be noindex")
	}
}
