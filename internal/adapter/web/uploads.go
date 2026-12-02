package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/orkhan-huseyn/kukilog/internal/feature/media"
	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

// upload takes one multipart "image" field and answers JSON for editor.js.
func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	s.uploadPart(w, r, "image", "Posting opens with an invite", func(body io.Reader) (any, error) {
		return s.media.Upload(r.Context(), auth.ActorFrom(r.Context()), body)
	})
}

// uploadPart streams one multipart field to store and answers JSON. Nothing is written to disk.
func (s *Server) uploadPart(w http.ResponseWriter, r *http.Request, field, forbidden string, store func(io.Reader) (any, error)) {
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
		if part.FormName() != field {
			continue
		}
		out, err := store(part)
		var ve *apperr.ValidationError
		var tooBig *http.MaxBytesError
		switch {
		case err == nil:
			writeJSON(w, http.StatusOK, out)
		case errors.As(err, &ve):
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": ve.Msg})
		case errors.As(err, &tooBig):
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "Images can be up to 5 MB"})
		case errors.Is(err, apperr.ErrForbidden):
			writeJSON(w, http.StatusForbidden, map[string]any{"error": forbidden})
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
