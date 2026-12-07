package web

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/orkhan-huseyn/kukijar/internal/feature/media"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
	"github.com/orkhan-huseyn/kukijar/internal/platform/storage"
)

// mediaFile streams a stored image from the private bucket. ServeMux has already cleaned the path,
// so ".." can't climb out of /media/. Files are never overwritten, so browsers and CDNs keep them for a year.
func (s *Server) mediaFile(w http.ResponseWriter, r *http.Request) {
	viewer := ""
	if u := userFrom(r.Context()); u != nil {
		viewer = u.ID
	}
	private, allowed, err := s.media.Private(r.Context(), r.PathValue("path"), viewer)
	if err != nil {
		logErr(r, "media", err)
		http.Error(w, "storage error", http.StatusBadGateway)
		return
	}
	if !allowed { // a picture in someone's draft: as if it didn't exist
		http.NotFound(w, r)
		return
	}
	f, err := s.store.Open(r.Context(), r.PathValue("path"))
	if errors.Is(err, storage.ErrNotFound) {
		http.NotFound(w, r)
		return
	} else if err != nil {
		logErr(r, "media", err)
		http.Error(w, "storage error", http.StatusBadGateway)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", f.ContentType)
	if private { // becomes public once posted, so shared caches must not keep it
		w.Header().Set("Cache-Control", "private, no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", f.Modified, f)
}

// upload takes one multipart "image" field and answers JSON for editor.js: {id, url, width, height}.
// The body is streamed straight to the service; nothing is written to disk.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, media.MaxBytes+64<<10)
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Send the image as a form upload"})
		return
	}
	for {
		part, err := mr.NextPart()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "No image in the upload"})
			return
		}
		if part.FormName() != "image" {
			continue
		}
		img, err := s.media.Upload(r.Context(), auth.ActorFrom(r.Context()), part)
		var ve *apperr.ValidationError
		var tooBig *http.MaxBytesError
		switch {
		case err == nil:
			writeJSON(w, http.StatusOK, img)
		case errors.As(err, &ve):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": ve.Msg})
		case errors.As(err, &tooBig):
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "Images can be up to 5 MB"})
		case errors.Is(err, apperr.ErrForbidden):
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Posting opens with an invite"})
		default:
			logErr(r, "upload", err)
			writeJSON(w, http.StatusBadGateway, map[string]any{"error": "Upload failed. Try again."})
		}
		return
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
