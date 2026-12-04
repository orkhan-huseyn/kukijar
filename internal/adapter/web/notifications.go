package web

import (
	"net/http"
	"time"

	"github.com/orkhan-huseyn/kukilog/internal/adapter/web/templates"
	"github.com/orkhan-huseyn/kukilog/internal/feature/notifications"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

func (s *Server) notificationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /notifications", s.notificationsPage)
	mux.HandleFunc("GET /slop-reasons", s.slopReasonsPage)
	mux.HandleFunc("POST /settings/notifications", s.toggleNotification)
}

func (s *Server) notificationsPage(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	ctx, actor := r.Context(), auth.ActorFrom(r.Context())
	seenAt := time.Now() // before listing, so nothing arriving meanwhile is marked seen unshown
	cursor := r.URL.Query().Get("cursor")
	pg, err := s.notes.List(ctx, actor, cursor)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var postIDs []string
	for _, it := range pg.Items {
		if it.Kind == notifications.Reaction {
			postIDs = append(postIDs, it.PostID)
		}
	}
	sums, err := s.reactions.Summaries(ctx, nil, postIDs)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view := templates.NotificationsPage{List: *pg, Summaries: sums, Older: cursor != "", Sheet: r.URL.Query().Get("sheet") == "1"}
	p := s.page(r, "Notifications · kukijar", "notifications")
	s.render(w, r, http.StatusOK, templates.Notifications(p, view))
	if cursor == "" {
		if err := s.notes.MarkSeen(ctx, actor, seenAt); err != nil {
			logErr(r, "mark notifications seen", err)
		}
	}
}

// toggleNotification flips one switch; it works as a plain form, and htmx swaps just the panel.
func (s *Server) toggleNotification(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	me := userFrom(r.Context())
	p := notifications.Prefs{Reactions: me.NotifyReactions, Follows: me.NotifyFollows, NewTracks: me.NotifyNewTracks}
	switch r.PostFormValue("toggle") {
	case "reactions":
		p.Reactions = !p.Reactions
	case "follows":
		p.Follows = !p.Follows
	case "tracks":
		p.NewTracks = !p.NewTracks
	default:
		http.Error(w, "unknown switch", http.StatusBadRequest)
		return
	}
	if err := s.notes.UpdateSettings(r.Context(), auth.ActorFrom(r.Context()), p); err != nil {
		s.fail(w, r, err)
		return
	}
	next := "/notifications#settings"
	if r.PostFormValue("sheet") == "1" {
		next = "/notifications?sheet=1"
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// slopReasonsPage lists every Slop reason on the viewer's own kukis; only they see it.
func (s *Server) slopReasonsPage(w http.ResponseWriter, r *http.Request) {
	if !s.requireUser(w, r) {
		return
	}
	groups, err := s.reactions.MySlopReasons(r.Context(), auth.ActorFrom(r.Context()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view := templates.SlopReasonsPage{All: groups, Show: r.URL.Query().Get("show")}
	s.render(w, r, http.StatusOK, templates.SlopReasons(s.page(r, "Slop reasons · kukijar", ""), view))
}
