package web

import (
	"net/http"

	"github.com/orkhan-huseyn/kukilog/static"
)

// shortcut: one-day cache without fingerprinted names; add hashes when assets change often.
func staticHandler() http.Handler {
	files := http.FileServerFS(static.FS)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=86400")
		files.ServeHTTP(w, r)
	})
}
