package web

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

const (
	cookiePKCE = "kk_pkce"
	cookieNext = "kk_next"
)

func (s *Server) authRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /login", s.login)
	mux.HandleFunc("GET /auth/{provider}", s.authOAuth)
	mux.HandleFunc("GET /auth/{provider}/callback", s.authCallback)
	mux.HandleFunc("POST /logout", s.logout)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	next := safeNext(r.URL.Query().Get("next"))
	if auth.ActorFrom(r.Context()) != nil {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	st := templates.LoginState{Next: next}
	if r.URL.Query().Get("cancelled") == "1" {
		st.Error = "Sign-in was cancelled. Try again."
	}
	s.renderLogin(w, r, http.StatusOK, st)
}

func (s *Server) renderLogin(w http.ResponseWriter, r *http.Request, status int, st templates.LoginState) {
	st.Enabled = s.auth != nil
	st.DevLogin = s.cfg.DevLogin
	s.render(w, r, status, templates.Login(s.page(r, "Sign in · kukijar", ""), st))
}

// startPKCE stores the verifier and return path in short-lived cookies and returns the challenge.
func (s *Server) startPKCE(w http.ResponseWriter, next string) string {
	verifier, challenge := auth.NewPKCE()
	s.setCookie(w, cookiePKCE, verifier, 15*time.Minute)
	s.setCookie(w, cookieNext, safeNext(next), 15*time.Minute)
	return challenge
}

func validProvider(p string) bool { return p == "github" || p == "google" }

func (s *Server) callbackURL(provider string) string {
	return s.cfg.AppURL + "/auth/" + provider + "/callback"
}

// authOAuth starts GitHub or Google sign-in.
func (s *Server) authOAuth(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if s.auth == nil || !validProvider(provider) {
		s.notFound(w, r)
		return
	}
	challenge := s.startPKCE(w, r.URL.Query().Get("next"))
	http.Redirect(w, r, s.auth.AuthorizeURL(provider, s.callbackURL(provider), challenge), http.StatusSeeOther)
}

func (s *Server) authCallback(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if s.auth == nil || !validProvider(provider) {
		s.notFound(w, r)
		return
	}
	q := r.URL.Query()
	if q.Get("error") != "" { // cancelled on GitHub's or Google's screen
		next := "/"
		if c, err := r.Cookie(cookieNext); err == nil {
			next = safeNext(c.Value)
		}
		http.Redirect(w, r, "/login?cancelled=1&next="+url.QueryEscape(next), http.StatusSeeOther)
		return
	}
	code := q.Get("code")
	verifier, err := r.Cookie(cookiePKCE)
	// The state must be this browser's challenge, so nobody can finish a sign-in they started in someone else's browser.
	if code == "" || err != nil || verifier.Value == "" ||
		subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(auth.Challenge(verifier.Value))) != 1 {
		s.renderLogin(w, r, http.StatusBadRequest, templates.LoginState{Next: "/",
			Error: "That sign-in didn't work. Please try again from this browser."})
		return
	}
	id, err := s.auth.SignIn(r.Context(), provider, code, verifier.Value, s.callbackURL(provider))
	var userID string
	if err == nil {
		userID, err = s.users.SignIn(r.Context(), id.Provider, id.Subject, id.Email)
	}
	if err != nil {
		logErr(r, "sign in", err)
		s.renderLogin(w, r, http.StatusBadRequest, templates.LoginState{Next: "/", Error: "Sign-in failed. Please try again."})
		return
	}
	s.setSession(w, auth.Actor{UserID: userID, Email: id.Email, Name: id.Name, Username: id.Username, Provider: id.Provider})
	s.setCookie(w, cookiePKCE, "", -1)
	next := "/"
	if c, err := r.Cookie(cookieNext); err == nil {
		next = safeNext(c.Value)
		s.setCookie(w, cookieNext, "", -1)
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.clearSession(w)
	next := safeNext(r.PostFormValue("next"))
	if next != "/" {
		next = "/login?next=" + url.QueryEscape(next)
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// safeNext only allows same-site paths so ?next= can't become an open redirect.
func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, `/\`) {
		return "/"
	}
	return next
}
