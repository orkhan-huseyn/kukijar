package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/orkhan-huseyn/kukilog/internal/platform/config"
)

func TestDevActor(t *testing.T) {
	s := &Server{cfg: config.Config{AppURL: "http://localhost:8080", SessionSecret: "x", DevLogin: true}}
	req := func(v string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(&http.Cookie{Name: cookieDev, Value: v})
		return r
	}
	if a := s.devActor(req("u1." + s.devSig("u1"))); a == nil || a.UserID != "u1" {
		t.Fatalf("signed cookie: %+v", a)
	}
	if a := s.devActor(req("u2." + s.devSig("u1"))); a != nil {
		t.Fatal("forged cookie accepted")
	}
	s.cfg.DevLogin = false
	if a := s.devActor(req("u1." + s.devSig("u1"))); a != nil {
		t.Fatal("cookie accepted with DEV_LOGIN off")
	}
	// the route doesn't exist unless DEV_LOGIN is on
	rec := httptest.NewRecorder()
	NewRouter(Deps{Cfg: s.cfg}).ServeHTTP(rec, httptest.NewRequest("GET", "/dev/login", nil))
	if rec.Code == http.StatusSeeOther {
		t.Fatal("/dev/login works with DEV_LOGIN off")
	}
}
