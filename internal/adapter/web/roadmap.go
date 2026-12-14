package web

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/roadmaps"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

func (s *Server) roadmapRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /tracks/{id}/roadmap/edit", s.roadmapEditForm)
	mux.HandleFunc("POST /tracks/{id}/roadmap/edit", s.roadmapEditSubmit)
	mux.HandleFunc("GET /tracks/{id}/roadmap/delete", s.roadmapDeleteForm)
	mux.HandleFunc("POST /tracks/{id}/roadmap/delete", s.roadmapDelete)
	mux.HandleFunc("POST /tracks/{id}/roadmap/steps/{step}/check", s.roadmapCheck)
}

// roadmapBase loads the owner's track for the editor; anyone else gets a 404, and a club track a 403.
func (s *Server) roadmapBase(w http.ResponseWriter, r *http.Request) (templates.RoadmapForm, bool) {
	if !s.requireUser(w, r) {
		return templates.RoadmapForm{}, false
	}
	t, err := s.tracks.Editable(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return templates.RoadmapForm{}, false
	}
	return templates.RoadmapForm{TrackID: t.ID, TrackTitle: t.Title, TrackURL: "/@" + userFrom(r.Context()).Handle + "/" + t.Slug}, true
}

// loadSaved fills in the stored roadmap: its version, steps and how many kukis sit on steps.
func (s *Server) loadSaved(r *http.Request, f *templates.RoadmapForm) (*roadmaps.Roadmap, error) {
	rm, err := s.roadmaps.Get(r.Context(), f.TrackID)
	if err != nil {
		return nil, err
	}
	f.Version, f.SavedSteps = rm.Version, len(rm.Steps)
	for _, st := range rm.Steps {
		f.Kukis += st.Kukis
	}
	return rm, nil
}

// roadmapEditForm is the editor: the saved steps with the current one open, or two empty steps for a new roadmap.
func (s *Server) roadmapEditForm(w http.ResponseWriter, r *http.Request) {
	f, ok := s.roadmapBase(w, r)
	if !ok {
		return
	}
	rm, err := s.loadSaved(r, &f)
	switch {
	case errors.Is(err, apperr.ErrNotFound):
		f.Steps, f.Open = make([]roadmaps.StepInput, 2), 0
	case err != nil:
		s.fail(w, r, err)
		return
	default:
		f.Open = -1
		for i, st := range rm.Steps {
			f.Steps = append(f.Steps, roadmaps.StepInput{ID: st.ID, Title: st.Title, BodyMD: st.BodyMD})
			if f.Open < 0 && st.CheckedAt == nil {
				f.Open = i
			}
		}
	}
	s.renderRoadmapForm(w, r, http.StatusOK, f)
}

// roadmapEditSubmit saves, or without JavaScript applies one row button and shows the form again.
func (s *Server) roadmapEditSubmit(w http.ResponseWriter, r *http.Request) {
	f, ok := s.roadmapBase(w, r)
	if !ok {
		return
	}
	var action string
	f.Version, f.Steps, action = parseRoadmapForm(r)
	if action != "save" {
		f.Open = applyAction(&f.Steps, action)
		s.renderRoadmapForm(w, r, http.StatusOK, f)
		return
	}
	_, err := s.roadmaps.Save(r.Context(), auth.ActorFrom(r.Context()), f.TrackID, f.Version, f.Steps)
	status := http.StatusUnprocessableEntity
	switch {
	case err == nil:
		http.Redirect(w, r, f.TrackURL+"/roadmap", http.StatusSeeOther)
		return
	case errors.Is(err, apperr.ErrConflict):
		f.Error, status = "This roadmap changed elsewhere. Reload to see it.", http.StatusConflict
	case apperr.Fields(err) != nil:
		f.Errors, f.Open = apperr.Fields(err), -1
	default:
		s.fail(w, r, err)
		return
	}
	s.renderRoadmapForm(w, r, status, f)
}

// parseRoadmapForm reads the rows: parallel id, title and body fields, in page order.
func parseRoadmapForm(r *http.Request) (version int, steps []roadmaps.StepInput, action string) {
	r.ParseForm()
	f := r.PostForm
	version, _ = strconv.Atoi(f.Get("version"))
	at := func(k string, i int) string {
		if v := f[k]; i < len(v) {
			return v[i]
		}
		return ""
	}
	for i := range f["title"] {
		steps = append(steps, roadmaps.StepInput{ID: at("id", i), Title: at("title", i), BodyMD: at("body", i)})
	}
	return version, steps, f.Get("action")
}

// applyAction applies the no-JavaScript buttons add, del:N, up:N and down:N, and returns the row
// to show open, or -1. The list always keeps one row to type in.
func applyAction(steps *[]roadmaps.StepInput, action string) int {
	s := *steps
	verb, arg, _ := strings.Cut(action, ":")
	i, err := strconv.Atoi(arg)
	ok := err == nil && i >= 0 && i < len(s)
	open := -1
	switch {
	case verb == "add" && len(s) < roadmaps.MaxSteps:
		s, open = append(s, roadmaps.StepInput{}), len(s)
	case verb == "del" && ok:
		s = slices.Delete(s, i, i+1)
	case verb == "up" && ok && i > 0:
		s[i-1], s[i], open = s[i], s[i-1], i-1
	case verb == "down" && ok && i < len(s)-1:
		s[i+1], s[i], open = s[i], s[i+1], i+1
	}
	if len(s) == 0 {
		s, open = append(s, roadmaps.StepInput{}), 0
	}
	*steps = s
	return open
}

func (s *Server) renderRoadmapForm(w http.ResponseWriter, r *http.Request, status int, f templates.RoadmapForm) {
	title := "Edit roadmap · kukijar"
	if f.Version == 0 {
		title = "Create roadmap · kukijar"
	}
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, status, templates.RoadmapEdit(s.page(r, title, ""), f))
}

// roadmapDeleteForm asks before deleting, for browsers without JavaScript; the editor uses a dialog.
func (s *Server) roadmapDeleteForm(w http.ResponseWriter, r *http.Request) {
	f, ok := s.roadmapBase(w, r)
	if !ok {
		return
	}
	if _, err := s.loadSaved(r, &f); err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.RoadmapDelete(s.page(r, "Delete roadmap · kukijar", ""), f))
}

func (s *Server) roadmapDelete(w http.ResponseWriter, r *http.Request) {
	f, ok := s.roadmapBase(w, r)
	if !ok {
		return
	}
	if err := s.roadmaps.Delete(r.Context(), auth.ActorFrom(r.Context()), f.TrackID); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, f.TrackURL+"/roadmap", http.StatusSeeOther)
}

// roadmapCheck checks or unchecks one step. htmx gets the steps list back to swap in; a plain form
// post goes back to the step.
func (s *Server) roadmapCheck(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	ctx, actor, me := r.Context(), auth.ActorFrom(r.Context()), userFrom(r.Context())
	if err := s.roadmaps.SetChecked(ctx, actor, r.PathValue("id"), r.PathValue("step"), r.PostFormValue("on") == "1"); err != nil {
		s.fail(w, r, err)
		return
	}
	t, err := s.tracks.Owned(ctx, actor, r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	bt, err := s.tracks.BySlug(ctx, me.Handle, t.Slug)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	tp := templates.TrackPage{Track: *bt, OwnerHandle: me.Handle, IsOwner: true, RoadmapTab: true}
	if err := s.loadRoadmap(r, &tp); err != nil || tp.Roadmap == nil {
		s.fail(w, r, cmp.Or(err, apperr.ErrNotFound))
		return
	}
	if !isHTMX(r) {
		i := slices.IndexFunc(tp.Roadmap.Steps, func(st roadmaps.Step) bool { return st.ID == r.PathValue("step") })
		http.Redirect(w, r, tp.TrackURL()+"/roadmap#step-"+strconv.Itoa(i+1), http.StatusSeeOther)
		return
	}
	s.render(w, r, http.StatusOK, templates.RoadmapSteps(s.page(r, "", ""), tp))
}
