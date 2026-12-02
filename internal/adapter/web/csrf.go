package web

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"time"
)

const (
	cookieCSRF = "kk_csrf"
	maxBody    = 6 << 20
)

type csrfKey struct{}

// csrf is a signed double-submit check: the cookie holds a random value and forms/htmx send its HMAC.
// Bearer-authenticated requests and /internal/ (own secret) are exempt.
func (s *Server) csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieCSRF)
		if err != nil || c.Value == "" {
			b := make([]byte, 24)
			rand.Read(b)
			c = &http.Cookie{Value: base64.RawURLEncoding.EncodeToString(b)}
			s.setCookie(w, cookieCSRF, c.Value, 365*24*time.Hour)
		}
		want := s.csrfToken(c.Value)

		safe := r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions
		bearer, _ := r.Context().Value(bearerKey{}).(bool)
		if !safe && !bearer && !strings.HasPrefix(r.URL.Path, "/internal/") {
			// Reading the form token parses the whole body, so cap it first: the largest body is a 5 MB photo.
			r.Body = http.MaxBytesReader(w, r.Body, maxBody)
			got := r.Header.Get("X-CSRF-Token")
			if got == "" {
				got = r.PostFormValue("csrf")
			}
			if !hmac.Equal([]byte(got), []byte(want)) {
				http.Error(w, "Your session expired. Go back, reload the page and try again.", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), csrfKey{}, want)))
	})
}

func (s *Server) csrfToken(cookie string) string {
	m := hmac.New(sha256.New, []byte(s.cfg.SessionSecret))
	m.Write([]byte(cookie))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func csrfFrom(ctx context.Context) string {
	t, _ := ctx.Value(csrfKey{}).(string)
	return t
}
