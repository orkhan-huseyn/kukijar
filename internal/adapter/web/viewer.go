package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/orkhan-huseyn/kukilog/internal/feature/users"
	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

type userKey struct{}

// loadUser attaches the signed-in user's profile and sends people without one to onboarding.
func (s *Server) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := auth.ActorFrom(r.Context())
		if a == nil || s.users == nil {
			next.ServeHTTP(w, r)
			return
		}
		u, err := s.users.Get(r.Context(), a.UserID)
		switch {
		case err == nil:
			r = r.WithContext(context.WithValue(r.Context(), userKey{}, u))
		case errors.Is(err, apperr.ErrNotFound):
			if r.Method == http.MethodGet && !onboardingExempt(r.URL.Path) {
				http.Redirect(w, r, "/onboarding?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
				return
			}
		default:
			s.serverError(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func onboardingExempt(path string) bool {
	for _, p := range []string{"/onboarding", "/auth/", "/logout", "/static/", "/healthz", "/internal/"} {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func userFrom(ctx context.Context) *users.User {
	u, _ := ctx.Value(userKey{}).(*users.User)
	return u
}

func logErr(r *http.Request, msg string, err error) {
	slog.Error(msg, "err", err, "path", r.URL.Path)
}
