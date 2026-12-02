package web

import (
	"errors"
	"net/http"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/feature/users"
	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

func (s *Server) onboardingRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /onboarding", s.onboardingForm)
	mux.HandleFunc("POST /onboarding", s.onboardingSubmit)
}

func (s *Server) onboardingForm(w http.ResponseWriter, r *http.Request) {
	a := auth.ActorFrom(r.Context())
	next := safeNext(r.URL.Query().Get("next"))
	if a == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	if userFrom(r.Context()) != nil {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	s.render(w, r, http.StatusOK, templates.Onboarding(s.page(r, "Welcome · kukilog", ""), templates.OnboardingForm{Next: next}))
}

func (s *Server) onboardingSubmit(w http.ResponseWriter, r *http.Request) {
	f := templates.OnboardingForm{
		Next:        safeNext(r.PostFormValue("next")),
		Handle:      r.PostFormValue("handle"),
		DisplayName: r.PostFormValue("display_name"),
	}
	_, err := s.users.Onboard(r.Context(), auth.ActorFrom(r.Context()), users.OnboardInput{Handle: f.Handle, DisplayName: f.DisplayName})
	var ve *apperr.ValidationError
	switch {
	case err == nil:
		http.Redirect(w, r, f.Next, http.StatusSeeOther)
	case errors.As(err, &ve):
		f.Errors = map[string]string{ve.Field: ve.Msg}
		s.render(w, r, http.StatusUnprocessableEntity, templates.Onboarding(s.page(r, "Welcome · kukilog", ""), f))
	case errors.Is(err, apperr.ErrForbidden):
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	default:
		logErr(r, "onboard", err)
		s.serverError(w, r)
	}
}
