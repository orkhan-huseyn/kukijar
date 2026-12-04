package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

// Local testing without OAuth. Only registered with DEV_LOGIN=true, which config.Load refuses
// unless APP_URL is http://localhost or http://127.0.0.1.

const cookieDev = "kk_dev"

func (s *Server) devRoutes(mux *http.ServeMux) {
	if s.cfg.DevLogin {
		mux.HandleFunc("GET /dev/login", s.devLogin)
	}
}

// devLogin signs in as ?as=<handle> (default orkan, the seeded sample user) and goes to ?next.
func (s *Server) devLogin(w http.ResponseWriter, r *http.Request) {
	handle := r.URL.Query().Get("as")
	if handle == "" {
		handle = "orkan"
	}
	u, err := s.users.ByHandle(r.Context(), handle)
	if err != nil {
		http.Error(w, "No user @"+handle+". Run make seed first.", http.StatusNotFound)
		return
	}
	s.setCookie(w, cookieDev, u.ID+"."+s.devSig(u.ID), sessionMaxAge)
	http.Redirect(w, r, safeNext(r.URL.Query().Get("next")), http.StatusSeeOther)
}

// devActor reads the signed dev cookie; nil when dev login is off or the cookie is missing or forged.
func (s *Server) devActor(r *http.Request) *auth.Actor {
	if !s.cfg.DevLogin {
		return nil
	}
	c, err := r.Cookie(cookieDev)
	if err != nil {
		return nil
	}
	id, sig, ok := strings.Cut(c.Value, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(s.devSig(id))) {
		return nil
	}
	return &auth.Actor{UserID: id, Provider: "dev"}
}

func (s *Server) devSig(id string) string {
	m := hmac.New(sha256.New, []byte("dev-login:"+s.cfg.SessionSecret))
	m.Write([]byte(id))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
