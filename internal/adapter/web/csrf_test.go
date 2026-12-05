package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/orkhan-huseyn/kukijar/internal/platform/config"
)

func TestCSRF(t *testing.T) {
	s := &Server{cfg: config.Config{AppURL: "http://x", SessionSecret: "k"}}
	h := s.csrf(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))

	// A GET issues the cookie.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	cookie := rec.Result().Cookies()[0]
	token := s.csrfToken(cookie.Value)

	post := func(form url.Values, header string, withCookie bool) int {
		req := httptest.NewRequest("POST", "/logout", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if header != "" {
			req.Header.Set("X-CSRF-Token", header)
		}
		if withCookie {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	cases := []struct {
		name string
		code int
	}{
		{"form token", post(url.Values{"csrf": {token}}, "", true)},
		{"header token", post(nil, token, true)},
	}
	for _, c := range cases {
		if c.code != 204 {
			t.Errorf("%s: got %d", c.name, c.code)
		}
	}
	bad := []struct {
		name string
		code int
	}{
		{"missing token", post(nil, "", true)},
		{"raw cookie value as token", post(url.Values{"csrf": {cookie.Value}}, "", true)},
		{"no cookie", post(url.Values{"csrf": {token}}, "", false)},
	}
	for _, c := range bad {
		if c.code != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", c.name, c.code)
		}
	}
}
