package web

import (
	"errors"
	"io"
	"net/http"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/feature/users"
	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

func (s *Server) settingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /settings", s.settingsPage)
	mux.HandleFunc("POST /settings", s.saveSettings)
	mux.HandleFunc("POST /settings/photo", s.savePhoto)
	mux.HandleFunc("POST /settings/photo/remove", s.removePhoto)
}

// savePhoto takes a multipart "photo" from app.js (CSRF in a header) and answers JSON.
func (s *Server) savePhoto(w http.ResponseWriter, r *http.Request) {
	s.uploadPart(w, r, "photo", "Sign in to add a photo", func(body io.Reader) (any, error) {
		url, err := s.media.Avatar(r.Context(), auth.ActorFrom(r.Context()), body)
		return map[string]string{"url": url}, err
	})
}

func (s *Server) removePhoto(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	if err := s.users.SetAvatar(r.Context(), auth.ActorFrom(r.Context()), nil); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/settings?saved=1", http.StatusSeeOther)
}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	me := userFrom(r.Context())
	f := templates.ProfileForm{Handle: me.Handle, DisplayName: me.DisplayName, Bio: me.Bio, Color: me.Color,
		Colors: users.Colors, Saved: r.URL.Query().Get("saved") == "1", Photo: me.AvatarUrl}
	s.render(w, r, http.StatusOK, templates.EditProfile(s.page(r, "Edit profile · kukilog", "me"), f))
}

func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	me := userFrom(r.Context())
	f := templates.ProfileForm{Handle: me.Handle, DisplayName: r.PostFormValue("display_name"), Bio: r.PostFormValue("bio"),
		Color: r.PostFormValue("color"), Colors: users.Colors, Photo: me.AvatarUrl}
	_, err := s.users.UpdateProfile(r.Context(), auth.ActorFrom(r.Context()),
		users.ProfileInput{DisplayName: f.DisplayName, Bio: f.Bio, Color: f.Color})
	var ve *apperr.ValidationError
	if errors.As(err, &ve) {
		f.Errors = map[string]string{ve.Field: ve.Msg}
		s.render(w, r, http.StatusUnprocessableEntity, templates.EditProfile(s.page(r, "Edit profile · kukilog", "me"), f))
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/settings?saved=1", http.StatusSeeOther)
}
