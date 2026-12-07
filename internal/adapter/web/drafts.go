package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/drafts"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

// Drafts answer JSON to editor.js and redirect plain forms, so posting works without JavaScript.
func (s *Server) draftRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /drafts", s.draftList)
	mux.HandleFunc("PUT /drafts/{id}", s.draftSave)
	mux.HandleFunc("DELETE /drafts/{id}", s.draftTrash)
	mux.HandleFunc("POST /drafts/{id}/trash", s.draftTrash)
	mux.HandleFunc("POST /drafts/{id}/restore", s.draftRestore)
	mux.HandleFunc("POST /drafts/{id}/discard", s.draftDiscard)
	mux.HandleFunc("POST /drafts/{id}/post", s.draftPost)
	mux.HandleFunc("POST /drafts/{id}/undo-post", s.draftUndo)
	mux.HandleFunc("POST /drafts/{id}/post-now", s.draftPostNow)
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json") || strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
}

// signedIn sends 401 to scripts (the editor keeps its local copy and asks to sign in again), the login page to forms.
func (s *Server) signedIn(w http.ResponseWriter, r *http.Request) bool {
	if userFrom(r.Context()) != nil {
		return true
	}
	if wantsJSON(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Sign in again to save"})
		return false
	}
	return s.requireUser(w, r)
}

// publishDue posts drafts whose wait ended while nothing was running: pages that show kukis call it first.
func (s *Server) publishDue(r *http.Request) {
	if s.drafts == nil {
		return
	}
	if _, err := s.drafts.PublishDue(r.Context()); err != nil {
		logErr(r, "publish due drafts", err)
	}
}

// limitMessage is what the editor says when today's kukis are used.
func limitMessage(limit int) string {
	if limit == 1 {
		return "You’ve posted today’s kuki. Next one at midnight."
	}
	return "You’ve posted today’s " + strconv.Itoa(limit) + " kukis. Next one at midnight."
}

// draftFail answers a drafts error: JSON with a status the editor acts on, or the usual page.
func (s *Server) draftFail(w http.ResponseWriter, r *http.Request, err error) {
	if !wantsJSON(r) {
		var ve *apperr.ValidationError
		if errors.As(err, &ve) {
			s.render(w, r, http.StatusUnprocessableEntity, templates.Message(s.page(r, "Not posted · kukijar", ""), "That didn’t work.", ve.Msg))
			return
		}
		s.fail(w, r, err)
		return
	}
	var pe *drafts.PostedError
	var ve *apperr.ValidationError
	switch {
	case errors.As(err, &pe):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Already posted", "post_url": "/p/" + pe.PostID})
	case errors.Is(err, apperr.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This draft was also changed somewhere else."})
	case errors.Is(err, apperr.ErrGone):
		writeJSON(w, http.StatusGone, map[string]string{"error": "This draft was deleted on another device."})
	case errors.Is(err, apperr.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This draft was deleted on another device."})
	case errors.Is(err, apperr.ErrForbidden):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Posting opens with an invite."})
	case errors.Is(err, apperr.ErrRateLimited):
		_, limit, _ := s.posts.Allowance(r.Context(), auth.ActorFrom(r.Context()))
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": limitMessage(limit)})
	case errors.As(err, &ve):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": ve.Msg})
	default:
		logErr(r, "drafts", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Something went wrong. Try again."})
	}
}

func (s *Server) draftList(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	s.publishDue(r)
	list, err := s.drafts.List(r.Context(), auth.ActorFrom(r.Context()))
	if err != nil {
		s.draftFail(w, r, err)
		return
	}
	if wantsJSON(r) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{"drafts": list})
		return
	}
	p := s.page(r, "Drafts · kukijar", "")
	s.render(w, r, http.StatusOK, templates.Drafts(p, list, r.URL.Query().Get("deleted")))
}

func (s *Server) draftSave(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, drafts.MaxBytes+4096)
	var in drafts.SaveInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		s.draftFail(w, r, apperr.Invalid("body", "This draft is too big to save"))
		return
	}
	rev, at, err := s.drafts.Save(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id"), in)
	if err != nil {
		s.draftFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revision": rev, "saved_at": at})
}

func (s *Server) draftTrash(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	id := r.PathValue("id")
	if err := s.drafts.Trash(r.Context(), auth.ActorFrom(r.Context()), id); err != nil {
		s.draftFail(w, r, err)
		return
	}
	s.draftDone(w, r, "/drafts?deleted="+id)
}

func (s *Server) draftRestore(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	if err := s.drafts.Restore(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id")); err != nil {
		s.draftFail(w, r, err)
		return
	}
	s.draftDone(w, r, "/drafts")
}

func (s *Server) draftDiscard(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	if err := s.drafts.Discard(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id")); err != nil {
		s.draftFail(w, r, err)
		return
	}
	s.draftDone(w, r, "/")
}

func (s *Server) draftPost(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	var in struct {
		Revision int `json:"revision"`
	}
	if wantsJSON(r) {
		json.NewDecoder(r.Body).Decode(&in)
	} else {
		in.Revision, _ = strconv.Atoi(r.PostFormValue("revision"))
	}
	id := r.PathValue("id")
	p, err := s.drafts.Post(r.Context(), auth.ActorFrom(r.Context()), id, in.Revision)
	if err != nil {
		s.draftFail(w, r, err)
		return
	}
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, p)
		return
	}
	http.Redirect(w, r, "/write?draft="+id, http.StatusSeeOther)
}

func (s *Server) draftUndo(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	id := r.PathValue("id")
	if err := s.drafts.Undo(r.Context(), auth.ActorFrom(r.Context()), id); err != nil {
		var pe *drafts.PostedError
		if !wantsJSON(r) && errors.As(err, &pe) {
			http.Redirect(w, r, "/write?draft="+id, http.StatusSeeOther) // the page says "Posted"
			return
		}
		s.draftFail(w, r, err)
		return
	}
	s.draftDone(w, r, "/write?draft="+id)
}

func (s *Server) draftPostNow(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	postID, err := s.drafts.PostNow(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id"))
	if err != nil {
		s.draftFail(w, r, err)
		return
	}
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]string{"post_url": "/p/" + postID})
		return
	}
	http.Redirect(w, r, "/p/"+postID, http.StatusSeeOther)
}

func (s *Server) draftDone(w http.ResponseWriter, r *http.Request, next string) {
	if wantsJSON(r) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}
