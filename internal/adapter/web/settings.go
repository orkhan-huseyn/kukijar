package web

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

func (s *Server) settingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /settings/profile", s.settingsPage)
	mux.HandleFunc("POST /settings/profile", s.saveSettings)
	mux.HandleFunc("POST /settings/appearance", s.saveTheme)
}

// saveTheme works as a plain form; app.js applies the pick at once and posts it in the background.
func (s *Server) saveTheme(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	err := s.users.SetTheme(r.Context(), auth.ActorFrom(r.Context()), r.PostFormValue("theme"))
	if ve := (*apperr.ValidationError)(nil); errors.As(err, &ve) {
		http.Error(w, ve.Msg, http.StatusBadRequest) // only a hand-made request gets here: the radios send a valid value
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, "/settings/profile?theme=saved#appearance", http.StatusSeeOther)
}

func (s *Server) profileForm(r *http.Request) templates.ProfileForm {
	me := userFrom(r.Context())
	host := s.cfg.AppURL
	if u, err := url.Parse(s.cfg.AppURL); err == nil && u.Host != "" {
		host = u.Host
	}
	f := templates.ProfileForm{Handle: me.Handle, DisplayName: me.DisplayName, Bio: me.Bio, Color: me.Color,
		Colors: users.Colors, Photo: me.AvatarPath, Host: host, Theme: me.Theme}
	if a := auth.ActorFrom(r.Context()); a != nil {
		f.Provider = a.Provider
	}
	return f
}

func (s *Server) settingsPage(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	f := s.profileForm(r)
	f.Saved = r.URL.Query().Get("saved") == "1"
	f.ThemeSaved = r.URL.Query().Get("theme") == "saved"
	s.render(w, r, http.StatusOK, templates.EditProfile(s.page(r, "Edit profile · kukijar", "me"), f))
}

// saveSettings takes the whole Edit profile form, photo included, so it works without JS.
// The photo goes first: if it's refused, nothing else is saved and the form keeps what was typed.
func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	actor := auth.ActorFrom(r.Context())
	f := s.profileForm(r)
	f.DisplayName, f.Bio, f.Color = r.PostFormValue("display_name"), r.PostFormValue("bio"), r.PostFormValue("color")

	var err error
	if file, _, ferr := r.FormFile("photo"); ferr == nil {
		defer file.Close()
		var path string
		if path, err = s.media.Avatar(r.Context(), actor, file); err == nil {
			f.Photo = &path
		}
	} else if r.PostFormValue("remove_photo") == "1" {
		if err = s.media.RemoveAvatar(r.Context(), actor); err == nil {
			f.Photo = nil
		}
	}
	if err == nil {
		_, err = s.users.UpdateProfile(r.Context(), actor, users.ProfileInput{DisplayName: f.DisplayName, Bio: f.Bio, Color: f.Color})
	}
	var ve *apperr.ValidationError
	if errors.As(err, &ve) {
		f.Errors = map[string]string{ve.Field: ve.Msg}
		s.render(w, r, http.StatusUnprocessableEntity, templates.EditProfile(s.page(r, "Edit profile · kukijar", "me"), f))
		return
	} else if err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/settings/profile?saved=1", http.StatusSeeOther)
}
