package web

import (
	"compress/gzip"
	"io"
	"io/fs"
	"net/http/httptest"
	"testing"

	"github.com/orkhan-huseyn/kukijar/static"
)

func TestStaticGzip(t *testing.T) {
	want, _ := fs.ReadFile(static.FS, "js/app.js")
	h := staticHandler()

	r := httptest.NewRequest("GET", "/js/app.js", nil)
	r.Header.Set("Accept-Encoding", "gzip, br")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Header().Get("Content-Encoding") != "gzip" || w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("headers: %v", w.Header())
	}
	zr, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(zr); string(got) != string(want) {
		t.Error("gzipped body differs from the file")
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/js/app.js", nil))
	if w.Header().Get("Content-Encoding") != "" || w.Body.String() != string(want) {
		t.Error("a client without gzip got a compressed body")
	}
}
