package web

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/oklog/ulid/v2"

	"github.com/orkhan-huseyn/kukijar/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukijar/internal/feature/drafts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/roadmaps"
	"github.com/orkhan-huseyn/kukijar/internal/feature/tracks"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/analytics"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

func (s *Server) writeRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /write", s.writeForm)
	mux.HandleFunc("POST /write", s.writeSubmit)
	mux.HandleFunc("GET /write/steps", s.writeSteps)
	mux.HandleFunc("POST /write/invite", s.writeInvite)
	mux.HandleFunc("GET /p/{id}/edit", s.editForm)
	mux.HandleFunc("POST /p/{id}/edit", s.editSubmit)
}

// writeForm is the editor: empty at /write, a draft at /write?draft={id}. ?track={id or slug} picks the track;
// otherwise it's the one last posted to.
func (s *Server) writeForm(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	if !userFrom(r.Context()).CanPost {
		s.renderNoInvite(w, r, http.StatusOK, templates.NoInvitePage{})
		return
	}
	q := r.URL.Query()
	wp := templates.WritePage{Content: posts.ParseContent(nil), TrackID: q.Get("track")}
	if id := q.Get("draft"); id != "" {
		d, err := s.drafts.Get(r.Context(), auth.ActorFrom(r.Context()), id)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		wp.DraftID, wp.Revision, wp.Status, wp.Content = d.ID, d.Revision, d.Status, d.Content
		wp.TrackID = ""
		if d.TrackID != nil {
			wp.TrackID = *d.TrackID
		}
		if d.PostID != nil {
			wp.PostURL = "/p/" + *d.PostID
		}
	}
	if wp.DraftID == "" { // ?step= comes from "Post a kuki to this step"
		wp.Content.StepID, wp.PickStep = q.Get("step"), !q.Has("step")
	}
	wp.Saved = q.Get("saved") == "1"
	analytics.Capture(userFrom(r.Context()).ID, "composer_opened", analytics.Props{"draft": wp.DraftID != ""})
	if q.Get("kept") == "1" {
		wp.Error = "This draft was also changed somewhere else. We kept both."
	}
	s.renderWrite(w, r, http.StatusOK, wp)
}

// writeSubmit is the editor without JavaScript. Every button saves the draft first (so nothing is lost),
// then adds, moves or removes chunks and attachments, or posts.
func (s *Server) writeSubmit(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	actor := auth.ActorFrom(r.Context())
	wp := composerForm(r)
	action := r.PostFormValue("action")
	editContent(&wp.Content, action)
	empty := strings.TrimSpace(wp.Content.Title) == "" && !slices.ContainsFunc(wp.Content.Chunks, func(c posts.ChunkContent) bool { return !c.Empty() })
	if wp.DraftID == "" && empty && action != "post" {
		http.Redirect(w, r, "/write", http.StatusSeeOther)
		return
	}
	if wp.DraftID == "" {
		wp.DraftID = ulid.Make().String()
	}
	kept := ""
	rev, err := s.saveForm(r, actor, &wp)
	if errors.Is(err, apperr.ErrConflict) || errors.Is(err, apperr.ErrGone) { // keep both: this text becomes a new draft
		wp.DraftID, wp.Revision, kept = ulid.Make().String(), 0, "&kept=1"
		rev, err = s.saveForm(r, actor, &wp)
	}
	if err != nil {
		s.writeError(w, r, wp, err)
		return
	}
	wp.Revision = rev
	next := "/write?draft=" + wp.DraftID
	switch {
	case wp.TrackID == "new":
		http.Redirect(w, r, "/tracks/new?next="+url.QueryEscape(next), http.StatusSeeOther)
		return
	case action == "post":
		postID, err := s.drafts.Post(r.Context(), actor, wp.DraftID, rev)
		if err != nil {
			s.writeError(w, r, wp, err)
			return
		}
		next, kept = "/p/"+postID, ""
	case action == "save":
		next += "&saved=1"
	}
	http.Redirect(w, r, next+kept, http.StatusSeeOther)
}

func (s *Server) saveForm(r *http.Request, actor *auth.Actor, wp *templates.WritePage) (int, error) {
	content, _ := json.Marshal(wp.Content)
	var track *string
	if wp.TrackID != "" && wp.TrackID != "new" {
		track = &wp.TrackID
	}
	rev, _, err := s.drafts.Save(r.Context(), actor, wp.DraftID, drafts.SaveInput{BaseRevision: wp.Revision, TrackID: track, Content: content})
	return rev, err
}

// writeError shows a posting or saving problem above the editor, keeping what was written.
func (s *Server) writeError(w http.ResponseWriter, r *http.Request, wp templates.WritePage, err error) {
	var ve *apperr.ValidationError
	switch {
	case errors.As(err, &ve):
		wp.Error = ve.Msg
	case errors.Is(err, apperr.ErrRateLimited):
		_, limit, _ := s.posts.Allowance(r.Context(), auth.ActorFrom(r.Context()))
		wp.Error = limitMessage(limit)
	default:
		s.fail(w, r, err)
		return
	}
	s.renderWrite(w, r, http.StatusUnprocessableEntity, wp)
}

// composerForm reads the no-JavaScript editor: one textarea per chunk, and nine parallel fields per attachment.
func composerForm(r *http.Request) templates.WritePage {
	r.ParseForm()
	f := r.PostForm
	wp := templates.WritePage{TrackID: f.Get("track"), DraftID: f.Get("draft"), TrackTitle: f.Get("track_title")}
	if !drafts.ValidID(wp.DraftID) {
		wp.DraftID = ""
	}
	wp.Revision, _ = strconv.Atoi(f.Get("revision"))
	wp.Content.V = 1
	// Every block is one entry in the att_* fields, in order; att_chunk says which chunk it's in.
	blocks := make([][]posts.Block, len(f["chunk"]))
	at := func(k string, i int) string {
		if v := f[k]; i < len(v) {
			return v[i]
		}
		return ""
	}
	for i, c := range f["att_chunk"] {
		n, err := strconv.Atoi(c)
		if err != nil || n < 0 || n >= len(blocks) {
			continue
		}
		b := posts.Block{ID: at("att_id", i), Type: at("att_type", i), MD: at("att_md", i), Lang: at("att_lang", i), LangAuto: at("att_auto", i) == "1",
			Text: at("att_text", i), Source: at("att_source", i), ImageID: at("att_image", i), Alt: at("att_alt", i), Tex: at("att_tex", i)}
		if b.Type == "text" && strings.TrimSpace(b.MD) == "" {
			continue // the empty boxes the form puts between blocks
		}
		blocks[n] = append(blocks[n], b)
	}
	for i, b := range blocks {
		wp.Content.Chunks = append(wp.Content.Chunks, posts.NewChunk("c"+strconv.Itoa(i+1), "", b))
	}
	if len(wp.Content.Chunks) == 0 {
		wp.Content = posts.ParseContent(nil)
	}
	wp.Content.Title = f.Get("title")
	wp.Content.StepID = f.Get("step")
	return wp
}

// editContent applies the no-JavaScript buttons: add, del-N, up-N, down-N, code-N, quote-N, formula-N, diagram-N
// (add that attachment to chunk N) and rm-N-M (remove attachment M of chunk N).
func editContent(c *posts.Content, action string) {
	parts := strings.Split(action, "-")
	n := func(k int) int {
		if k >= len(parts) {
			return -1
		}
		i, err := strconv.Atoi(parts[k])
		if err != nil {
			return -1
		}
		return i
	}
	i := n(1)
	ok := i >= 0 && i < len(c.Chunks)
	switch {
	case action == "add" && len(c.Chunks) < posts.MaxChunks:
		c.Chunks = append(c.Chunks, posts.NewChunk("c"+strconv.Itoa(len(c.Chunks)+1), "", nil))
	case parts[0] == "del" && ok && len(c.Chunks) > 1:
		c.Chunks = slices.Delete(c.Chunks, i, i+1)
	case parts[0] == "up" && ok && i > 0:
		c.Chunks[i-1], c.Chunks[i] = c.Chunks[i], c.Chunks[i-1]
	case parts[0] == "down" && ok && i < len(c.Chunks)-1:
		c.Chunks[i+1], c.Chunks[i] = c.Chunks[i], c.Chunks[i+1]
	case (parts[0] == "code" || parts[0] == "quote" || parts[0] == "formula" || parts[0] == "diagram") && ok:
		c.Chunks[i].Blocks = append(c.Chunks[i].Blocks, posts.Block{ID: ulid.Make().String(), Type: parts[0]})
	case parts[0] == "rm" && ok && n(2) >= 0:
		c.Chunks[i].Blocks = removeItem(c.Chunks[i].Blocks, n(2))
	}
}

// removeItem removes the m-th non-text block and joins the text on either side of it into one block.
func removeItem(blocks []posts.Block, m int) []posts.Block {
	for k, b := range blocks {
		if b.Type == "text" {
			continue
		}
		if m--; m >= 0 {
			continue
		}
		blocks = slices.Delete(blocks, k, k+1)
		if k > 0 && k < len(blocks) && blocks[k-1].Type == "text" && blocks[k].Type == "text" {
			blocks[k-1].MD = strings.TrimSpace(blocks[k-1].MD) + "\n\n" + strings.TrimSpace(blocks[k].MD)
			blocks = slices.Delete(blocks, k, k+1)
		}
		break
	}
	return blocks
}

func (s *Server) renderWrite(w http.ResponseWriter, r *http.Request, status int, wp templates.WritePage) {
	ctx := r.Context()
	actor := auth.ActorFrom(ctx)
	if !userFrom(ctx).CanPost {
		s.fail(w, r, apperr.ErrForbidden)
		return
	}
	wp.UserID = actor.UserID
	var err error
	if wp.Images, err = s.posts.ImageURLs(ctx, actor.UserID, wp.Content); err != nil {
		s.fail(w, r, err)
		return
	}
	wp.HTML, wp.TextHTML = wp.HTML[:0], wp.TextHTML[:0]
	for _, c := range wp.Content.Chunks {
		wp.HTML = append(wp.HTML, s.posts.ChunkHTML(c, wp.Images))
		texts := make([]string, len(c.Blocks))
		for j, b := range c.Blocks {
			if b.Type == "text" {
				texts[j] = s.posts.TextHTML(b.MD)
			}
		}
		wp.TextHTML = append(wp.TextHTML, texts)
	}
	title := "Post a kuki · kukijar"
	if wp.PostID != "" { // editing: the track is fixed and edits don't use the daily allowance
		title = "Edit kuki · kukijar"
	} else {
		if wp.Tracks, err = s.tracks.ByOwner(ctx, actor.UserID); err != nil {
			s.fail(w, r, err)
			return
		}
		if len(wp.Tracks) == 0 {
			http.Redirect(w, r, "/tracks/new?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			return
		}
		match := func(t trackRow) bool { return wp.TrackID != "" && (t.ID == wp.TrackID || t.Slug == wp.TrackID) }
		if i := slices.IndexFunc(wp.Tracks, match); i >= 0 {
			wp.TrackID = wp.Tracks[i].ID
		} else if wp.DraftID != "" {
			wp.TrackID = "" // the draft's track was deleted: ask for one
		} else if last := s.posts.LastTrack(ctx, actor.UserID); last != "" {
			wp.TrackID = last
		} else {
			wp.TrackID = wp.Tracks[0].ID
		}
		if wp.Left, wp.Limit, err = s.posts.Allowance(ctx, actor); err != nil {
			s.fail(w, r, err)
			return
		}
		if wp.Left == 0 {
			wp.LimitMsg = limitMessage(wp.Limit)
		}
	}
	if wp.TrackID != "" {
		if wp.Steps, err = s.roadmaps.Steps(ctx, wp.TrackID); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	want := &wp.Content.StepID
	if wp.PickStep {
		want = nil
	}
	wp.Content.StepID = roadmaps.DefaultStep(wp.Steps, want)
	p := s.page(r, title, "")
	p.Content = true
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, r, status, templates.Write(p, wp))
}

// writeInvite checks an invite link pasted by someone who can't post yet, so they can open it.
func (s *Server) writeInvite(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	if userFrom(r.Context()).CanPost {
		http.Redirect(w, r, "/write", http.StatusSeeOther)
		return
	}
	raw := r.PostFormValue("code")
	ni := templates.NoInvitePage{Code: raw}
	code := inviteCode(raw)
	if code == "" {
		ni.Error = "Paste your invite link first."
		s.renderNoInvite(w, r, http.StatusUnprocessableEntity, ni)
		return
	}
	inv, err := s.users.Invite(r.Context(), code)
	switch {
	case errors.Is(err, apperr.ErrNotFound):
		host := strings.TrimPrefix(strings.TrimPrefix(s.cfg.AppURL, "https://"), "http://")
		ni.Error = "That doesn’t look like an invite. Invite links look like " + host + "/invite/ followed by 12 letters and numbers."
	case err != nil:
		s.fail(w, r, err)
		return
	case inv.State != users.InviteValid:
		ni.Error = "This invite was already used or has expired. Ask the member who sent it for a new one; their unused invite comes back to them."
	default:
		ni.Found = &templates.FoundInvite{Code: inv.Code, InviterName: inv.Inviter.DisplayName, InviterColor: inv.Inviter.Color,
			InviterPhoto: inv.Inviter.AvatarPath, Expires: inv.ExpiresAt.Format("2 January")}
	}
	status := http.StatusOK
	if ni.Error != "" {
		status = http.StatusUnprocessableEntity
	}
	s.renderNoInvite(w, r, status, ni)
}

// inviteCode takes the code out of a pasted invite link, or returns a bare code as it is.
func inviteCode(raw string) string {
	s := strings.TrimSpace(raw)
	if _, after, ok := strings.Cut(s, "/invite/"); ok {
		s = after
	}
	s, _, _ = strings.Cut(s, "?")
	s, _, _ = strings.Cut(s, "#")
	return strings.ToUpper(strings.Trim(s, "/ "))
}

func (s *Server) renderNoInvite(w http.ResponseWriter, r *http.Request, status int, ni templates.NoInvitePage) {
	p := s.page(r, "Post a kuki · kukijar", "")
	s.render(w, r, status, templates.NoInvite(p, ni))
}

type trackRow = tracks.ListTracksByOwnerRow

// editForm is the same editor for a posted kuki: Save changes, no drafts, no wait, no daily limit.
func (s *Server) editForm(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	t, err := s.posts.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if t.Post.AuthorID != userFrom(r.Context()).ID {
		s.fail(w, r, apperr.ErrForbidden)
		return
	}
	c := posts.ContentOf(t.Chunks)
	c.Title = t.Post.Title
	if t.Post.StepID != nil {
		c.StepID = *t.Post.StepID
	}
	s.renderWrite(w, r, http.StatusOK, templates.WritePage{PostID: t.Post.ID, TrackTitle: t.Track.Title, TrackID: t.Post.TrackID, Content: c})
}

// editSubmit saves a posted kuki: JSON {content} from editor.js, or the plain form.
func (s *Server) editSubmit(w http.ResponseWriter, r *http.Request) {
	if !s.signedIn(w, r) {
		return
	}
	id := r.PathValue("id")
	if wantsJSON(r) {
		var in struct {
			Content posts.Content `json:"content"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, drafts.MaxBytes)).Decode(&in); err != nil {
			s.draftFail(w, r, apperr.Invalid("body", "Bad content"))
			return
		}
		reopened, err := s.posts.Update(r.Context(), auth.ActorFrom(r.Context()), id, in.Content)
		if err != nil {
			s.draftFail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"post_url": postURL(id, reopened)})
		return
	}
	wp := composerForm(r)
	wp.PostID = id
	if action := r.PostFormValue("action"); action != "save" {
		editContent(&wp.Content, action)
		s.renderWrite(w, r, http.StatusOK, wp)
		return
	}
	reopened, err := s.posts.Update(r.Context(), auth.ActorFrom(r.Context()), id, wp.Content)
	if err != nil {
		s.writeError(w, r, wp, err)
		return
	}
	http.Redirect(w, r, postURL(id, reopened), http.StatusSeeOther)
}

func postURL(id string, reopened bool) string {
	if reopened {
		return "/p/" + id + "?reopened=1"
	}
	return "/p/" + id
}

// writeSteps is the step picker for one of the viewer's tracks, swapped in when the track changes.
func (s *Server) writeSteps(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	var steps []roadmaps.Step
	t, err := s.tracks.Owned(r.Context(), auth.ActorFrom(r.Context()), r.URL.Query().Get("track"))
	if err == nil {
		steps, err = s.roadmaps.Steps(r.Context(), t.ID)
	}
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, http.StatusOK, templates.StepPicker(steps, roadmaps.DefaultStep(steps, nil), false))
}
