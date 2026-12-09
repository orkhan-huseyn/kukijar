package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/static"
)

// gzipped holds compressed copies of the text files, made once: embedded files never change.
var gzipped = map[string][]byte{}

// Asset URLs carry ?v=<hash of all static files>, so a deploy busts browser caches.
func init() {
	h := sha256.New()
	fs.WalkDir(static.FS, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := fs.ReadFile(static.FS, p)
			h.Write(b)
			if ext := path.Ext(p); (ext == ".js" || ext == ".css" || ext == ".svg") && len(b) > 1024 {
				var buf bytes.Buffer
				zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
				zw.Write(b)
				zw.Close()
				gzipped[p] = buf.Bytes()
			}
		}
		return nil
	})
	templates.AssetVersion = hex.EncodeToString(h.Sum(nil))[:10]
}

func staticHandler() http.Handler {
	files := http.FileServerFS(static.FS)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		if gz, ok := gzipped[strings.TrimPrefix(r.URL.Path, "/")]; ok {
			w.Header().Set("Vary", "Accept-Encoding")
			// shortcut: any "gzip" in Accept-Encoding counts, even gzip;q=0, which no browser sends.
			if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				w.Header().Set("Content-Encoding", "gzip")
				http.ServeContent(w, r, r.URL.Path, time.Time{}, bytes.NewReader(gz))
				return
			}
		}
		files.ServeHTTP(w, r)
	})
}
