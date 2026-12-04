package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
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
	for _, p := range []string{"/onboarding", "/auth/", "/logout", "/static/", "/media/", "/healthz", "/internal/"} {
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

// logErr logs at error level with the request's details, pointing the log line's source at the caller.
func logErr(r *http.Request, msg string, err error) {
	if clientGone(r) {
		return // the visitor left; their canceled queries are not our errors
	}
	var pc [1]uintptr
	runtime.Callers(2, pc[:])
	rec := slog.NewRecord(time.Now(), slog.LevelError, msg, pc[0])
	rec.Add("err", err, "method", r.Method, "path", r.URL.Path, "user_agent", r.UserAgent(), "referer", r.Referer())
	_ = slog.Default().Handler().Handle(r.Context(), rec)
}

// clientGone reports whether the visitor closed the connection. Only Canceled: no request-wide
// deadline exists, so a DeadlineExceeded comes from our own timeouts and is a real error.
func clientGone(r *http.Request) bool {
	return errors.Is(r.Context().Err(), context.Canceled)
}

// requireUser sends signed-out visitors to sign in and reports whether the handler should go on.
func (s *Server) requireUser(w http.ResponseWriter, r *http.Request) bool {
	if userFrom(r.Context()) == nil {
		http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
		return false
	}
	return true
}

// fail maps a service error to a page: one place for every handler.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, apperr.ErrNotFound):
		s.notFound(w, r)
	case errors.Is(err, apperr.ErrForbidden):
		if userFrom(r.Context()) == nil {
			s.requireUser(w, r)
			return
		}
		s.render(w, r, http.StatusForbidden, templates.Message(s.page(r, "Not allowed · kukijar", ""),
			"You can’t do that yet.", "Posting opens with an invite from a member."))
	case errors.Is(err, apperr.ErrRateLimited):
		s.render(w, r, http.StatusTooManyRequests, templates.Message(s.page(r, "Slow down · kukijar", ""),
			"That’s all for today.", "You’ve used today’s posts. Come back tomorrow."))
	default:
		logErr(r, "request failed", err)
		s.serverError(w, r)
	}
}
