package web

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	applog "github.com/orkhan-huseyn/kukilog/internal/platform/log"
)

const (
	cookieAccess  = "kk_at"
	cookieRefresh = "kk_rt"
	sessionMaxAge = 30 * 24 * time.Hour
)

type bearerKey struct{}

// authenticate puts the Actor in the context from a Bearer token (API/mobile) or the session cookies (web),
// refreshing an expired cookie session with the refresh token.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if a := s.devActor(r); a != nil {
			next.ServeHTTP(w, r.WithContext(withActor(ctx, a)))
			return
		}
		if s.verifier == nil {
			next.ServeHTTP(w, r)
			return
		}
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			a, err := s.verifier.Verify(strings.TrimPrefix(h, "Bearer "))
			if err != nil {
				http.Error(w, "invalid token", http.StatusUnauthorized)
				return
			}
			ctx = context.WithValue(withActor(ctx, a), bearerKey{}, true)
		} else if a := s.cookieActor(w, r); a != nil {
			ctx = withActor(ctx, a)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) cookieActor(w http.ResponseWriter, r *http.Request) *auth.Actor {
	at, err := r.Cookie(cookieAccess)
	if err != nil {
		return nil
	}
	a, err := s.verifier.Verify(at.Value)
	if err == nil {
		return a
	}
	if rt, rerr := r.Cookie(cookieRefresh); errors.Is(err, auth.ErrExpired) && rerr == nil {
		if sess, err := s.auth.Refresh(r.Context(), rt.Value); err == nil {
			if a, err := s.verifier.Verify(sess.AccessToken); err == nil {
				s.setSession(w, sess)
				return a
			}
		}
	}
	s.clearSession(w)
	return nil
}

func withActor(ctx context.Context, a *auth.Actor) context.Context {
	applog.SetUser(ctx, a.UserID)
	return auth.WithActor(ctx, a)
}

func (s *Server) setSession(w http.ResponseWriter, sess *auth.Session) {
	s.setCookie(w, cookieAccess, sess.AccessToken, sessionMaxAge)
	s.setCookie(w, cookieRefresh, sess.RefreshToken, sessionMaxAge)
}

func (s *Server) clearSession(w http.ResponseWriter) {
	s.setCookie(w, cookieAccess, "", -1)
	s.setCookie(w, cookieRefresh, "", -1)
	s.setCookie(w, cookieDev, "", -1)
}

// setCookie sets a cookie for maxAge; a negative maxAge deletes it.
func (s *Server) setCookie(w http.ResponseWriter, name, value string, maxAge time.Duration) {
	age := int(maxAge.Seconds())
	if maxAge < 0 {
		age = -1 // int(-1ns.Seconds()) is 0, which would keep the cookie for the browser session
	}
	http.SetCookie(w, &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: strings.HasPrefix(s.cfg.AppURL, "https://"), SameSite: http.SameSiteLaxMode,
	})
}
