package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/clubs"
	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/roadmaps"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

func (s *Server) clubRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /reads", s.reads)
	mux.HandleFunc("GET /reads/new", s.clubStartForm)
	mux.HandleFunc("GET /reads/new/isbn/{isbn}", s.clubLookup)
	mux.HandleFunc("POST /reads", s.clubStart)
	mux.HandleFunc("GET /reads/{slug}", s.clubPage)
	mux.HandleFunc("GET /reads/{slug}/{n}", s.clubChapter)
	mux.HandleFunc("GET /reads/{slug}/join", s.clubJoinForm)
	mux.HandleFunc("POST /reads/{slug}/requests", s.clubRequest)
	mux.HandleFunc("POST /reads/{slug}/requests/{user}/approve", s.clubApprove)
	mux.HandleFunc("POST /reads/{slug}/requests/{user}/decline", s.clubDecline)
	mux.HandleFunc("POST /reads/{slug}/leave", s.clubLeave)
	mux.HandleFunc("GET /reads/{slug}/members/{user}/remove", s.clubRemoveForm)
	mux.HandleFunc("POST /reads/{slug}/members/{user}/remove", s.clubRemove)
	mux.HandleFunc("POST /reads/{slug}/chapters", s.clubChapters)
	mux.HandleFunc("GET /reads/{slug}/end", s.clubEndForm)
	mux.HandleFunc("POST /reads/{slug}/end", s.clubEnd)
}

// clubView loads the read at the path's slug and reads the page's query: the host tools tab, "all"
// and view=club (the host looks at the club page).
func (s *Server) clubView(r *http.Request) (templates.ClubView, error) {
	pg, err := s.clubs.Get(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("slug"))
	if err != nil {
		return templates.ClubView{}, err
	}
	q := r.URL.Query()
	v := templates.ClubView{Page: pg, AsReader: q.Get("view") == "club", AllShown: q.Get("all") == "1", Tab: q.Get("tab")}
	if !slices.Contains([]string{"requests", "members", "chapters"}, v.Tab) {
		v.Tab = ""
	}
	if v.Tab == "chapters" && q.Get("saved") == "1" {
		v.Notice = "Chapters saved. Every member’s track is updated."
	}
	v.TrackName = "Reading " + pg.Club.Title
	if r := []rune(v.TrackName); len(r) > 80 {
		v.TrackName = string(r[:80])
	}
	return v, nil
}

func (s *Server) clubPageMeta(r *http.Request, v templates.ClubView) templates.Page {
	p := s.page(r, v.Club.Title+" · Book club · kukijar", "reads")
	p.Canonical = s.cfg.AppURL + v.URL()
	p.Description = "A book club reading " + v.Club.Title
	if v.Club.Authors != "" {
		p.Description += " by " + v.Club.Authors
	}
	p.Description += ", one chapter at a time. Each reader posts to their own track."
	return p
}

func (s *Server) clubPage(w http.ResponseWriter, r *http.Request) {
	v, err := s.clubView(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderClub(w, r, http.StatusOK, v)
}

func (s *Server) renderClub(w http.ResponseWriter, r *http.Request, status int, v templates.ClubView) {
	if v.State == clubs.StateHost {
		w.Header().Set("Cache-Control", "no-store") // answers to the host's question are private
	}
	s.render(w, r, status, templates.ClubPage(s.clubPageMeta(r, v), v))
}

// clubJoinForm is the join form on its own page, for browsers without JavaScript.
func (s *Server) clubJoinForm(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	v, err := s.clubView(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if v.State != clubs.StateNone {
		http.Redirect(w, r, v.URL(), http.StatusSeeOther)
		return
	}
	s.render(w, r, http.StatusOK, templates.ClubJoin(s.clubPageMeta(r, v), v))
}

// reason turns a refusal like "forbidden: this read is full" into a sentence, or "" for a plain one.
func reason(err error) string {
	msg, ok := strings.CutPrefix(err.Error(), apperr.ErrForbidden.Error()+": ")
	if !errors.Is(err, apperr.ErrForbidden) || !ok {
		return ""
	}
	r := []rune(msg)
	r[0] = unicode.ToUpper(r[0])
	return string(r) + "."
}

// clubRequest sends the join form. A refusal shows in the form again: in the dialog with htmx, else on its page.
func (s *Server) clubRequest(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	ctx, slug := r.Context(), r.PathValue("slug")
	answer, trackName := r.PostFormValue("answer"), r.PostFormValue("track_name")
	err := s.clubs.Request(ctx, auth.ActorFrom(ctx), slug, answer, trackName)
	if err == nil {
		http.Redirect(w, r, "/reads/"+slug, http.StatusSeeOther)
		return
	}
	fields := apperr.Fields(err)
	if msg := reason(err); msg != "" {
		fields = map[string]string{"form": msg}
	}
	if fields == nil {
		s.fail(w, r, err)
		return
	}
	v, verr := s.clubView(r)
	if verr != nil {
		s.fail(w, r, verr)
		return
	}
	v.Answer, v.TrackName, v.Errors, v.JoinOpen = answer, trackName, fields, true
	if v.State != clubs.StateNone { // asked in another tab, or the read closed: the page says why
		v.JoinOpen = false
	}
	if isHTMX(r) { // htmx swaps 2xx only
		s.renderClub(w, r, http.StatusOK, v)
		return
	}
	s.render(w, r, http.StatusUnprocessableEntity, templates.ClubJoin(s.clubPageMeta(r, v), v))
}

// hostAction runs one host decision. htmx gets the host tools back with notice; a plain form post
// goes back to the tab. A refusal with a reason shows on the host tools.
func (s *Server) hostAction(w http.ResponseWriter, r *http.Request, tab string, do func(v templates.ClubView) (notice string, err error)) {
	if !s.requireUser(w, r) {
		return
	}
	v, err := s.clubView(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if v.State != clubs.StateHost {
		s.fail(w, r, apperr.ErrForbidden)
		return
	}
	notice, err := do(v)
	msg := ""
	if err != nil {
		if msg = reason(err); msg == "" && apperr.Fields(err) == nil {
			s.fail(w, r, err)
			return
		}
	}
	if err == nil && !isHTMX(r) {
		to := v.URL() + "?tab=" + tab
		if tab == "chapters" {
			to += "&saved=1" // the chapters form posts without htmx, so the notice comes back in the link
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
		return
	}
	nv, verr := s.clubView(r)
	if verr != nil {
		s.fail(w, r, verr)
		return
	}
	nv.Tab, nv.Notice = tab, notice
	if err != nil {
		nv.Errors = apperr.Fields(err)
		if msg != "" {
			nv.Errors = map[string]string{"form": msg}
		}
	}
	status := http.StatusOK
	if err != nil && !isHTMX(r) {
		status = http.StatusUnprocessableEntity
	}
	s.renderClub(w, r, status, nv)
}

func findRequest(v templates.ClubView, userID string) (clubs.Request, bool) {
	i := slices.IndexFunc(v.Requests, func(q clubs.Request) bool { return q.ID == userID })
	if i < 0 {
		return clubs.Request{}, false
	}
	return v.Requests[i], true
}

func findMember(v templates.ClubView, userID string) (clubs.Member, bool) {
	i := slices.IndexFunc(v.People, func(m clubs.Member) bool { return m.ID == userID })
	if i < 0 {
		return clubs.Member{}, false
	}
	return v.People[i], true
}

func (s *Server) clubApprove(w http.ResponseWriter, r *http.Request) {
	s.hostAction(w, r, "requests", func(v templates.ClubView) (string, error) {
		q, ok := findRequest(v, r.PathValue("user"))
		if !ok {
			return "", apperr.ErrNotFound
		}
		first := firstWord(q.Name)
		return "Approved. " + first + " is in, gets a notification and a track with the open chapters. The answer is deleted.",
			s.clubs.Approve(r.Context(), auth.ActorFrom(r.Context()), v.Club.Slug, q.ID)
	})
}

func (s *Server) clubDecline(w http.ResponseWriter, r *http.Request) {
	s.hostAction(w, r, "requests", func(v templates.ClubView) (string, error) {
		q, ok := findRequest(v, r.PathValue("user"))
		if !ok {
			return "", apperr.ErrNotFound
		}
		first := firstWord(q.Name)
		notice := "Declined. " + first + " isn’t notified and can ask again after 7 days. The answer is deleted."
		if q.Again {
			notice = "Declined a second time, so " + first + " can’t ask to join this read again. No notification is sent."
		}
		return notice, s.clubs.Decline(r.Context(), auth.ActorFrom(r.Context()), v.Club.Slug, q.ID)
	})
}

func (s *Server) clubRemove(w http.ResponseWriter, r *http.Request) {
	s.hostAction(w, r, "members", func(v templates.ClubView) (string, error) {
		m, ok := findMember(v, r.PathValue("user"))
		if !ok {
			return "", apperr.ErrNotFound
		}
		return m.Name + " was removed. Their track is theirs again, and their kukis left the chapter pages.",
			s.clubs.Remove(r.Context(), auth.ActorFrom(r.Context()), v.Club.Slug, m.ID)
	})
}

func (s *Server) clubChapters(w http.ResponseWriter, r *http.Request) {
	s.hostAction(w, r, "chapters", func(v templates.ClubView) (string, error) {
		r.ParseForm()
		ids, titles := r.PostForm["id"], r.PostForm["title"]
		var edits []clubs.ChapterEdit
		for i, t := range titles {
			e := clubs.ChapterEdit{Title: t}
			if i < len(ids) {
				e.ID = ids[i]
			}
			edits = append(edits, e)
		}
		return "Chapters saved. Every member’s track is updated.", s.clubs.EditChapters(r.Context(), auth.ActorFrom(r.Context()), v.Club.Slug, edits)
	})
}

func (s *Server) clubEnd(w http.ResponseWriter, r *http.Request) {
	s.hostAction(w, r, "requests", func(v templates.ClubView) (string, error) {
		return "", s.clubs.End(r.Context(), auth.ActorFrom(r.Context()), v.Club.Slug)
	})
}

// clubLeave takes a member out of the read; their track stays theirs.
func (s *Server) clubLeave(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	if err := s.clubs.Leave(r.Context(), auth.ActorFrom(r.Context()), r.PathValue("slug")); err != nil {
		s.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/reads/"+r.PathValue("slug"), http.StatusSeeOther)
}

// clubRemoveForm and clubEndForm ask before the host acts, for browsers without JavaScript.
func (s *Server) clubRemoveForm(w http.ResponseWriter, r *http.Request) {
	s.hostConfirm(w, r, r.PathValue("user"))
}

func (s *Server) clubEndForm(w http.ResponseWriter, r *http.Request) {
	s.hostConfirm(w, r, "")
}

func (s *Server) hostConfirm(w http.ResponseWriter, r *http.Request, userID string) {
	if !s.requireUser(w, r) {
		return
	}
	v, err := s.clubView(r)
	if err == nil && v.State != clubs.StateHost {
		err = apperr.ErrForbidden
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var m *clubs.Member
	if userID != "" {
		found, ok := findMember(v, userID)
		if !ok || found.Host {
			s.notFound(w, r)
			return
		}
		m = &found
	}
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, http.StatusOK, templates.ClubConfirm(s.clubPageMeta(r, v), v, m))
}

func firstWord(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return name
}

// clubChapter is a chapter page: its kukis newest first, with "Older kukis" like the feed.
func (s *Server) clubChapter(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	n, err := strconv.Atoi(r.PathValue("n"))
	if err != nil {
		s.notFound(w, r)
		return
	}
	cp, err := s.clubs.Chapter(ctx, auth.ActorFrom(ctx), r.PathValue("slug"), n)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	at, id := time.Now().Add(time.Hour), "~"
	if c := r.URL.Query().Get("cursor"); c != "" {
		if at, id, err = posts.DecodeCursor(c); err != nil {
			s.notFound(w, r)
			return
		}
	}
	rows, err := s.clubs.Kukis(ctx, cp.Chapter.ID, at, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	v := templates.ChapterView{ChapterPage: cp}
	for _, k := range rows {
		v.Cards = append(v.Cards, templates.Card{ID: k.Post.ID, URL: "/p/" + k.Post.Slug, Title: k.Post.Title, AuthorName: k.User.DisplayName,
			AuthorHandle: k.User.Handle, AuthorColor: k.User.Color, AuthorPhoto: k.User.AvatarPath, TrackTitle: k.TrackTitle,
			TrackURL: "/@" + k.User.Handle + "/" + k.TrackSlug, At: k.Post.CreatedAt, HTML: k.BodyHtml, Folded: k.Post.Folded})
	}
	if len(rows) == clubs.KukiPageSize {
		last := rows[len(rows)-1].Post
		v.More = posts.EncodeCursor(last.CreatedAt, last.ID)
	}
	if err := s.decorate(r, v.Cards); err != nil {
		s.fail(w, r, err)
		return
	}
	p := s.page(r, fmt.Sprintf("%s · Chapter %d of %s · kukijar", cp.Chapter.Title, n, cp.Club.Title), "reads")
	p.Canonical = s.cfg.AppURL + v.URL()
	p.Description = fmt.Sprintf("Kukis on chapter %d, %s, from the book club reading %s.", n, cp.Chapter.Title, cp.Club.Title)
	p.Content = true
	s.render(w, r, http.StatusOK, templates.ChapterPage(p, v))
}

// openChapters keeps a club track's open chapters for the composer's step picker. club says the track
// is a club track: a kuki there needs a chapter.
func (s *Server) openChapters(ctx context.Context, trackID string, steps []roadmaps.Step) (open []roadmaps.Step, club bool, err error) {
	ids, club, err := s.clubs.OpenSteps(ctx, trackID)
	if err != nil || !club {
		return steps, false, err
	}
	for _, st := range steps {
		if slices.Contains(ids, st.ID) {
			open = append(open, st)
		}
	}
	return open, true, nil
}

// chapterDefault is the chapter a kuki on a club track starts on: want when it is open, else the latest
// open one. A nil want asks for the latest, like roadmaps.DefaultStep.
func chapterDefault(steps []roadmaps.Step, want *string) string {
	if want != nil && slices.ContainsFunc(steps, func(st roadmaps.Step) bool { return st.ID == *want }) {
		return *want
	}
	if len(steps) == 0 {
		return ""
	}
	return steps[len(steps)-1].ID
}

// clubStartForm is the Start a read page, with today and every 2 weeks filled in.
func (s *Server) clubStartForm(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	f := templates.StartForm{StartsOn: clubs.Today().Format("2006-01-02"), PaceDays: 14,
		Question: "What do you want to get out of this book?"}
	s.renderStart(w, r, http.StatusOK, f)
}

// clubStart starts the read and opens its page; a refusal shows the form again with the reasons.
func (s *Server) clubStart(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	ctx := r.Context()
	if err := r.ParseForm(); err != nil {
		s.fail(w, r, apperr.Invalid("form", "The form could not be read."))
		return
	}
	f := templates.StartForm{ISBN: r.PostForm.Get("isbn"), Book: r.PostForm.Get("book"), Authors: r.PostForm.Get("authors"), Question: r.PostForm.Get("question"),
		Topics: r.PostForm.Get("topics"), TrackName: r.PostForm.Get("track_name"), StartsOn: r.PostForm.Get("starts_on"),
		Chapters: r.PostForm["title"]}
	if lines, ok := r.PostForm["chapter_lines"]; ok { // the form without JavaScript
		f.Chapters = strings.Split(strings.Join(lines, "\n"), "\n")
	}
	f.PaceDays, _ = strconv.Atoi(r.PostForm.Get("pace_days"))
	in := clubs.StartInput{Title: f.Book, Authors: f.Authors, ISBN: f.ISBN, Question: f.Question, Chapters: f.Chapters,
		PaceDays: f.PaceDays, TrackName: f.TrackName}
	if file, _, err := r.FormFile("cover"); err == nil {
		defer file.Close()
		in.Cover = file
	}
	in.StartsOn, _ = time.Parse("2006-01-02", f.StartsOn)
	if strings.TrimSpace(f.Topics) != "" {
		in.Topics = strings.Split(f.Topics, ",")
	}
	c, err := s.clubs.Start(ctx, auth.ActorFrom(ctx), in)
	if err == nil {
		http.Redirect(w, r, "/reads/"+c.Slug, http.StatusSeeOther)
		return
	}
	fields := apperr.Fields(err)
	if msg := reason(err); msg != "" {
		fields = map[string]string{"form": msg}
	}
	if fields == nil {
		s.fail(w, r, err)
		return
	}
	for k, msg := range fields {
		if strings.HasPrefix(k, "chapters[") {
			fields["chapters"] = msg
		}
	}
	f.Errors = fields
	s.renderStart(w, r, http.StatusUnprocessableEntity, f)
}

func (s *Server) renderStart(w http.ResponseWriter, r *http.Request, status int, f templates.StartForm) {
	ctx := r.Context()
	var busy *clubs.Busy
	var err error
	f.Cap, busy, err = s.clubs.MayHost(ctx, auth.ActorFrom(ctx))
	switch {
	case errors.Is(err, clubs.ErrHostBusy):
		f.CantHost = fmt.Sprintf("You already host a read. You can start another one when %s ends on %s.", busy.Title, busy.EndsOn.Format("Jan 2"))
	case errors.Is(err, clubs.ErrHostTrust):
		f.CantHost = "You can’t host yet. Hosts are full members with Steady or Trusted trust, and yours is lower. You can still join reads."
	case errors.Is(err, clubs.ErrHostProbation):
		f.CantHost = "You can’t host yet. Hosts are full members, and you are still new here. You can still join reads."
	case err != nil:
		s.fail(w, r, err)
		return
	}
	if f.Known, err = s.discover.TopTopics(ctx, 200); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, status, templates.StartPage(s.page(r, "Start a read · kukijar", "reads"), f))
}

// clubLookup is what Open Library knows about an ISBN, for the Start a read form to fill its empty fields.
// A failure is a status line, never an error: the host fills the form by hand.
func (s *Server) clubLookup(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	b, err := s.clubs.Lookup(r.Context(), r.PathValue("isbn"))
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{"found": true, "status": templates.LookupStatus(b),
			"title": b.Title, "authors": strings.Join(b.Authors, ", "), "chapters": b.Chapters, "cover": b.CoverURL})
	case apperr.Fields(err)["isbn"] != "":
		writeJSON(w, http.StatusOK, map[string]any{"status": apperr.Fields(err)["isbn"] + "."})
	case errors.Is(err, apperr.ErrNotFound):
		writeJSON(w, http.StatusOK, map[string]any{"status": "Open Library doesn’t know this ISBN, so fill in the book below."})
	default:
		logErr(r, "open library", err)
		writeJSON(w, http.StatusOK, map[string]any{"status": "Open Library didn’t answer, so fill in the book below. You can paste the ISBN again later."})
	}
}

// reads is the Reads page: reads that take requests and have places left.
func (s *Server) reads(w http.ResponseWriter, r *http.Request) {
	soon, underway, err := s.clubs.List(r.Context(), auth.ActorFrom(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p := s.page(r, "Reads · Book clubs · kukijar", "reads")
	p.Canonical = s.cfg.AppURL + "/reads"
	p.Description = "Read a book together on kukijar, one chapter at a time. Each reader posts to their own track."
	s.render(w, r, http.StatusOK, templates.ReadsPage(p, templates.ReadsView{Soon: soon, Underway: underway}))
}
