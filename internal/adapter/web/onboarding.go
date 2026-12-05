package web

import (
	"errors"
	"math/rand/v2"
	"net/http"
	"strings"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

func (s *Server) onboardingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /onboarding", s.onboardingForm)
	mux.HandleFunc("POST /onboarding", s.onboardingSubmit)
	mux.HandleFunc("GET /onboarding/handle", s.onboardingHandle)
}

func (s *Server) onboardingForm(w http.ResponseWriter, r *http.Request) {
	a := auth.ActorFrom(r.Context())
	next := safeNext(r.URL.Query().Get("next"))
	if a == nil {
		http.Redirect(w, r, "/login?next="+next, http.StatusSeeOther)
		return
	}
	if userFrom(r.Context()) != nil {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	f := templates.OnboardingForm{Next: next, Provider: a.Provider, Handle: suggestHandle(a), DisplayName: a.Name,
		Colors: users.Colors, Color: users.Colors[rand.IntN(len(users.Colors))]}
	f.HandleErr = s.handleErr(r, f.Handle)
	s.renderWelcome(w, r, http.StatusOK, f)
}

func (s *Server) onboardingSubmit(w http.ResponseWriter, r *http.Request) {
	a := auth.ActorFrom(r.Context())
	f := templates.OnboardingForm{
		Next:        safeNext(r.PostFormValue("next")),
		Handle:      r.PostFormValue("handle"),
		DisplayName: r.PostFormValue("display_name"),
		Color:       r.PostFormValue("color"),
		Colors:      users.Colors,
	}
	_, err := s.users.Onboard(r.Context(), a, users.OnboardInput{Handle: f.Handle, DisplayName: f.DisplayName, Color: f.Color})
	var ve *apperr.ValidationError
	switch {
	case err == nil:
		http.Redirect(w, r, f.Next, http.StatusSeeOther)
	case errors.As(err, &ve):
		f.Provider = a.Provider
		if ve.Field == "handle" {
			f.HandleErr = ve.Msg
		} else {
			f.Errors = map[string]string{ve.Field: ve.Msg}
		}
		s.renderWelcome(w, r, http.StatusUnprocessableEntity, f)
	case errors.Is(err, apperr.ErrForbidden):
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	default:
		logErr(r, "onboard", err)
		s.serverError(w, r)
	}
}

// onboardingHandle is the htmx check under the handle field.
func (s *Server) onboardingHandle(w http.ResponseWriter, r *http.Request) {
	h := r.URL.Query().Get("handle")
	s.render(w, r, http.StatusOK, templates.HandleMsg(h, s.handleErr(r, h)))
}

func (s *Server) handleErr(r *http.Request, handle string) string {
	if handle == "" {
		return ""
	}
	var ve *apperr.ValidationError
	if err := s.users.CheckHandle(r.Context(), handle); errors.As(err, &ve) {
		return ve.Msg
	} else if err != nil {
		logErr(r, "check handle", err)
	}
	return ""
}

func (s *Server) renderWelcome(w http.ResponseWriter, r *http.Request, status int, f templates.OnboardingForm) {
	s.render(w, r, status, templates.Welcome(s.page(r, "Welcome · kukijar", ""), f))
}

// suggestHandle uses GitHub's username, or for Google and email users the part of the email before @.
func suggestHandle(a *auth.Actor) string {
	h := a.Username
	if h == "" {
		h, _, _ = strings.Cut(a.Email, "@")
	}
	h = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}
		return -1
	}, strings.ToLower(h))
	if len(h) > 20 {
		h = h[:20]
	}
	return h
}
