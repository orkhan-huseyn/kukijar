package web

import (
	"net/http"
	"net/mail"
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
	mux.HandleFunc("POST /auth/magic", s.authMagic)
	mux.HandleFunc("GET /auth/callback", s.authCallback)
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
	st.MagicLink = s.cfg.MagicLinkEnabled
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

// authOAuth starts GitHub or Google sign-in; both are enabled as providers in Supabase.
func (s *Server) authOAuth(w http.ResponseWriter, r *http.Request) {
	provider := r.PathValue("provider")
	if s.auth == nil || (provider != "github" && provider != "google") {
		s.notFound(w, r)
		return
	}
	challenge := s.startPKCE(w, r.URL.Query().Get("next"))
	http.Redirect(w, r, s.auth.AuthorizeURL(provider, s.cfg.AppURL+"/auth/callback", challenge), http.StatusSeeOther)
}

func (s *Server) authMagic(w http.ResponseWriter, r *http.Request) {
	if s.auth == nil || !s.cfg.MagicLinkEnabled {
		s.notFound(w, r)
		return
	}
	st := templates.LoginState{Next: safeNext(r.PostFormValue("next")), Email: strings.TrimSpace(r.PostFormValue("email"))}
	if addr, err := mail.ParseAddress(st.Email); err != nil || addr.Address != st.Email {
		st.EmailError = "Enter a full email address, like name@example.com"
		s.renderLogin(w, r, http.StatusUnprocessableEntity, st)
		return
	}
	challenge := s.startPKCE(w, st.Next)
	if err := s.auth.SendMagicLink(r.Context(), st.Email, s.cfg.AppURL+"/auth/callback", challenge); err != nil {
		logErr(r, "send magic link", err)
		st.EmailError = "We couldn't send the email. Please try again in a minute."
		s.renderLogin(w, r, http.StatusBadGateway, st)
		return
	}
	s.render(w, r, http.StatusOK, templates.CheckInbox(s.page(r, "Check your inbox · kukijar", ""),
		st.Email, st.Next, r.PostFormValue("resend") == "1"))
}

func (s *Server) authCallback(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("error") != "" { // cancelled on GitHub's or Google's screen
		next := "/"
		if c, err := r.Cookie(cookieNext); err == nil {
			next = safeNext(c.Value)
		}
		http.Redirect(w, r, "/login?cancelled=1&next="+url.QueryEscape(next), http.StatusSeeOther)
		return
	}
	code := r.URL.Query().Get("code")
	verifier, err := r.Cookie(cookiePKCE)
	if s.auth == nil || code == "" || err != nil || verifier.Value == "" {
		// Also hit when a magic link is opened in a different browser than the one that asked for it.
		s.renderLogin(w, r, http.StatusBadRequest, templates.LoginState{Next: "/",
			Error: "That sign-in link didn't work. Open it in the browser you started from, or try again."})
		return
	}
	sess, err := s.auth.ExchangeCode(r.Context(), code, verifier.Value)
	if err != nil {
		logErr(r, "exchange code", err)
		s.renderLogin(w, r, http.StatusBadRequest, templates.LoginState{Next: "/", Error: "Sign-in failed. Please try again."})
		return
	}
	s.setSession(w, sess)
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
