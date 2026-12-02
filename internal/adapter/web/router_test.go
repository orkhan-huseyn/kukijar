package web

import (
	"net/http/httptest"
	"testing"

	"github.com/orkhan-huseyn/kukilog/internal/platform/config"
)

func TestHealthz(t *testing.T) {
	h := NewRouter(config.Config{AppURL: "http://x"}, nil)
	for path, want := range map[string]int{"/healthz": 200, "/healthz?db=1": 503} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != want {
			t.Errorf("%s: got %d, want %d", path, rec.Code, want)
		}
	}
}
