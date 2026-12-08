// Package drafts keeps kukis being written, private to their author, and posts them after a 10-second wait.
package drafts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orkhan-huseyn/kukijar/internal/feature/posts"
	"github.com/orkhan-huseyn/kukijar/internal/feature/users"
	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/auth"
)

const (
	MaxDrafts = 100
	MaxBytes  = 256 << 10
	Wait      = 10 * time.Second
)

// ErrFull is returned when someone with 100 drafts starts another.
var ErrFull = apperr.Invalid("draft", "You have 100 drafts. Delete one to start another.")

// PostedError is a conflict on undo: the kuki was already published.
type PostedError struct{ PostID string }

func (e *PostedError) Error() string { return "already posted" }
func (e *PostedError) Unwrap() error { return apperr.ErrConflict }

type Service struct {
	pool  *pgxpool.Pool
	q     *Queries
	users *users.Service
	posts *posts.Service
	after func(time.Duration, func()) // time.AfterFunc; tests replace it
}

func NewService(pool *pgxpool.Pool, u *users.Service, p *posts.Service) *Service {
	return &Service{pool: pool, q: New(pool), users: u, posts: p,
		after: func(d time.Duration, f func()) { time.AfterFunc(d, f) }}
}

// Item is one row of the drafts list.
type Item struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"` // the first line of text, or the first attachment's kind
	Track     string    `json:"track"`
	Chunks    int       `json:"chunks"`
	Error     string    `json:"error,omitempty"` // why posting it failed, if it did
	UpdatedAt time.Time `json:"updated_at"`
}

// List is the author's drafts, newest first, without empty ones. The editor hides the one that's open.
func (s *Service) List(ctx context.Context, actor *auth.Actor) ([]Item, error) {
	if actor == nil {
		return nil, apperr.ErrForbidden
	}
	rows, err := s.q.ListDrafts(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	out := []Item{}
	for _, r := range rows {
		c := posts.ParseContent(r.Content)
		title, n := summary(c)
		if title == "" {
			continue
		}
		it := Item{ID: r.ID, Title: title, Track: r.TrackTitle, Chunks: n, UpdatedAt: r.UpdatedAt}
		if r.LastError != nil {
			it.Error = *r.LastError
		}
		out = append(out, it)
	}
	return out, nil
}

var mdMarks = strings.NewReplacer("**", "", "__", "", "`", "", "\\", "", "*", "", "_", "")

// summary is a draft's first line of text (or "Picture", "Code"…) and how many chunks have something in them.
func summary(c posts.Content) (title string, chunks int) {
	kinds := map[string]string{"code": "Code", "quote": "Quote", "picture": "Picture", "formula": "Formula"}
	for _, ch := range c.Chunks {
		if ch.Empty() {
			continue
		}
		chunks++
		if title != "" {
			continue
		}
		for _, line := range strings.Split(ch.Text(), "\n") {
			line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "-*+ "))
			if line = mdMarks.Replace(line); line != "" {
				if r := []rune(line); len(r) > 80 {
					line = string(r[:79]) + "…"
				}
				title = line
				break
			}
		}
		if items := ch.Items(); title == "" && len(items) > 0 {
			title = kinds[items[0].Type]
		}
	}
	return title, chunks
}

// View is one draft as the editor opens it.
type View struct {
	ID        string
	TrackID   *string
	Content   posts.Content
	Revision  int
	Status    string // editing, posting or posted
	PublishAt *time.Time
	PostID    *string
	LastError string
}

// Get opens a draft. Anyone but its author, and drafts in the trash or discarded, get not found.
func (s *Service) Get(ctx context.Context, actor *auth.Actor, id string) (*View, error) {
	if actor == nil {
		return nil, apperr.ErrForbidden
	}
	d, err := s.q.GetDraft(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (d.AuthorID != actor.UserID || d.DeletedAt != nil)) {
		return nil, apperr.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	out := &View{ID: d.ID, TrackID: d.TrackID, Content: posts.ParseContent(d.Content), Revision: int(d.Revision),
		Status: d.Status, PublishAt: d.PublishAt, PostID: d.PostID}
	if d.LastError != nil {
		out.LastError = *d.LastError
	}
	return out, nil
}

type SaveInput struct {
	BaseRevision int             `json:"base_revision"` // 0 creates the draft
	TrackID      *string         `json:"track_id"`
	Content      json.RawMessage `json:"content"`
}

// Save creates or updates a draft. It's safe to repeat: the same content sent again with an older
// revision returns the current one. Other changes on an old revision are a conflict and overwrite nothing;
// a discarded draft is gone. Saving never uses a daily kuki.
func (s *Service) Save(ctx context.Context, actor *auth.Actor, id string, in SaveInput) (revision int, savedAt time.Time, err error) {
	if err := s.canWrite(ctx, actor); err != nil {
		return 0, time.Time{}, err
	}
	if !ValidID(id) {
		return 0, time.Time{}, apperr.Invalid("id", "Bad draft id")
	}
	if len(in.Content) > MaxBytes {
		return 0, time.Time{}, apperr.Invalid("content", "This draft is too big to save")
	}
	var c posts.Content
	if err := json.Unmarshal(in.Content, &c); err != nil {
		return 0, time.Time{}, apperr.Invalid("content", "Bad draft content")
	}
	if err := c.Check(); err != nil {
		return 0, time.Time{}, err
	}
	c.V = 1
	content, _ := json.Marshal(c)
	if in.TrackID != nil && *in.TrackID == "" {
		in.TrackID = nil
	}

	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		// Two saves of a new draft (a retry and the tab-closing save) wait here, so the second sees the first.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", id); err != nil {
			return err
		}
		if in.TrackID != nil {
			if ok, err := s.ownsTrack(ctx, tx, actor.UserID, *in.TrackID); err != nil {
				return err
			} else if !ok {
				in.TrackID = nil // a deleted or someone else's track: the editor asks for one again
			}
		}
		cur, err := q.LockDraft(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			n, err := q.CountLive(ctx, actor.UserID)
			if err != nil {
				return err
			}
			if n >= MaxDrafts {
				return ErrFull
			}
			row, err := q.InsertDraft(ctx, InsertDraftParams{ID: id, AuthorID: actor.UserID, TrackID: in.TrackID, Content: content})
			revision, savedAt = int(row.Revision), row.UpdatedAt
			return err
		} else if err != nil {
			return err
		}
		switch {
		case cur.AuthorID != actor.UserID:
			return apperr.ErrNotFound
		case cur.Status == "discarded" || cur.DeletedAt != nil:
			return apperr.ErrGone
		case cur.Status != "editing":
			return apperr.ErrConflict
		case int(cur.Revision) != in.BaseRevision:
			if jsonEqual(cur.Content, content) && ptrEq(cur.TrackID, in.TrackID) {
				revision, savedAt = int(cur.Revision), cur.UpdatedAt
				return nil
			}
			return apperr.ErrConflict
		}
		row, err := q.UpdateDraft(ctx, UpdateDraftParams{ID: id, Revision: cur.Revision, Content: content, TrackID: in.TrackID})
		revision, savedAt = int(row.Revision), row.UpdatedAt
		return err
	})
	return revision, savedAt, err
}

// canWrite: only people who can post write drafts. Those who lost access may still open and delete theirs.
func (s *Service) canWrite(ctx context.Context, actor *auth.Actor) error {
	if actor == nil {
		return apperr.ErrForbidden
	}
	u, err := s.users.Get(ctx, actor.UserID)
	if errors.Is(err, apperr.ErrNotFound) || (err == nil && !u.CanPost) {
		return apperr.ErrForbidden
	}
	return err
}

func (s *Service) ownsTrack(ctx context.Context, tx pgx.Tx, userID, trackID string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM tracks WHERE id = $1 AND owner_id = $2)", trackID, userID).Scan(&ok)
	return ok, err
}

func jsonEqual(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return bytes.Equal(a, b)
	}
	xa, _ := json.Marshal(x)
	ya, _ := json.Marshal(y)
	return bytes.Equal(xa, ya)
}

func ptrEq(a, b *string) bool { return (a == nil) == (b == nil) && (a == nil || *a == *b) }

// Trash hides a draft; Restore brings it back (Undo). The daily cleanup removes trash after a day.
func (s *Service) Trash(ctx context.Context, actor *auth.Actor, id string) error {
	return s.one(actor, func(uid string) (int64, error) {
		return s.q.TrashDraft(ctx, TrashDraftParams{ID: id, AuthorID: uid})
	})
}

func (s *Service) Restore(ctx context.Context, actor *auth.Actor, id string) error {
	return s.one(actor, func(uid string) (int64, error) {
		return s.q.RestoreDraft(ctx, RestoreDraftParams{ID: id, AuthorID: uid})
	})
}

// Discard deletes a draft for good. It works on a draft whose first save hasn't arrived yet, so that
// save gets 410 instead of bringing it back.
func (s *Service) Discard(ctx context.Context, actor *auth.Actor, id string) error {
	if actor == nil {
		return apperr.ErrForbidden
	}
	if !ValidID(id) {
		return apperr.ErrNotFound
	}
	n, err := s.q.DiscardDraft(ctx, DiscardDraftParams{ID: id, AuthorID: actor.UserID})
	if err == nil && n == 0 {
		return apperr.ErrConflict // posting, posted or someone else's: nothing to discard
	}
	return err
}

func (s *Service) one(actor *auth.Actor, f func(userID string) (int64, error)) error {
	if actor == nil {
		return apperr.ErrForbidden
	}
	n, err := f(actor.UserID)
	if err == nil && n == 0 {
		return apperr.ErrNotFound
	}
	return err
}

// Posting is the 10-second wait: the editor counts down from PublishAt - ServerNow, not the device clock.
type Posting struct {
	PublishAt time.Time `json:"publish_at"`
	ServerNow time.Time `json:"server_now"`
}

// Post checks the draft can be published and starts the wait. In one transaction that locks the author's row
// it checks posting access, the track, the limits and the daily allowance; the waiting draft takes a place.
func (s *Service) Post(ctx context.Context, actor *auth.Actor, id string, revision int) (Posting, error) {
	if actor == nil {
		return Posting{}, apperr.ErrForbidden
	}
	var out Posting
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if err := s.posts.Reserve(ctx, tx, actor); err != nil {
			return err
		}
		q := s.q.WithTx(tx)
		d, err := q.LockDraft(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && (d.AuthorID != actor.UserID || d.DeletedAt != nil)) {
			return apperr.ErrNotFound
		} else if err != nil {
			return err
		}
		if d.Status != "editing" || int(d.Revision) != revision {
			return apperr.ErrConflict
		}
		if err := s.posts.Validate(ctx, tx, actor.UserID, d.TrackID, posts.ParseContent(d.Content)); err != nil {
			return err
		}
		row, err := q.SetPosting(ctx, id)
		out = Posting{PublishAt: row.PublishAt, ServerNow: row.ServerNow}
		return err
	})
	if err == nil {
		s.after(out.PublishAt.Sub(out.ServerNow)+100*time.Millisecond, s.publishLater)
	}
	return out, err
}

// Undo puts a waiting draft back to editing; the place it took is free again.
// After it was published it's a conflict carrying the post, which stays.
func (s *Service) Undo(ctx context.Context, actor *auth.Actor, id string) error {
	if actor == nil {
		return apperr.ErrForbidden
	}
	n, err := s.q.UndoPosting(ctx, UndoPostingParams{ID: id, AuthorID: actor.UserID})
	if err != nil || n > 0 {
		return err
	}
	return s.notWaiting(ctx, actor, id)
}

// PostNow publishes a waiting draft at once and returns the new post's id.
func (s *Service) PostNow(ctx context.Context, actor *auth.Actor, id string) (string, error) {
	if actor == nil {
		return "", apperr.ErrForbidden
	}
	if _, err := s.q.PublishNow(ctx, PublishNowParams{ID: id, AuthorID: actor.UserID}); err != nil {
		return "", err
	}
	if _, err := s.PublishDue(ctx); err != nil {
		return "", err
	}
	d, err := s.Get(ctx, actor, id)
	switch {
	case err != nil:
		return "", err
	case d.Status == "posted" && d.PostID != nil:
		return *d.PostID, nil
	case d.LastError != "":
		return "", apperr.Invalid("draft", d.LastError)
	}
	return "", apperr.ErrConflict
}

// notWaiting explains why a draft isn't waiting to post: already posted (PostedError), or not there.
func (s *Service) notWaiting(ctx context.Context, actor *auth.Actor, id string) error {
	d, err := s.Get(ctx, actor, id)
	if err != nil {
		return err
	}
	if d.Status == "posted" && d.PostID != nil {
		return &PostedError{PostID: *d.PostID}
	}
	return apperr.ErrConflict
}

func (s *Service) publishLater() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := s.PublishDue(ctx); err != nil {
		slog.Error("drafts: publish due", "err", err)
	}
}

// PublishDue publishes every draft whose wait is over, each exactly once: rows are taken with
// FOR UPDATE SKIP LOCKED, so the timer, a page load, app start and the cron can all call it at once.
// A draft that can't be published goes back to editing with last_error set.
func (s *Service) PublishDue(ctx context.Context) (int, error) {
	n := 0
	for {
		found := false
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
			q := s.q.WithTx(tx)
			d, err := q.NextDue(ctx)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			} else if err != nil {
				return err
			}
			found = true
			sp, err := tx.Begin(ctx) // a savepoint: a failed publish rolls back alone
			if err != nil {
				return err
			}
			var p posts.Post
			if d.TrackID == nil {
				err = apperr.Invalid("track", "Pick a track for this kuki")
			} else {
				p, err = s.posts.Publish(ctx, sp, d.AuthorID, *d.TrackID, posts.ParseContent(d.Content))
			}
			if err != nil {
				sp.Rollback(ctx)
				msg := "Posting failed. Try again."
				var ve *apperr.ValidationError
				if errors.As(err, &ve) {
					msg = ve.Msg
				} else {
					slog.Error("drafts: publish", "draft", d.ID, "err", err)
				}
				return q.MarkFailed(ctx, MarkFailedParams{ID: d.ID, LastError: &msg})
			}
			if err := sp.Commit(ctx); err != nil {
				return err
			}
			n++
			return q.MarkPosted(ctx, MarkPostedParams{ID: d.ID, PostID: &p.ID})
		})
		if err != nil || !found {
			return n, err
		}
	}
}

// Cleanup is the daily sweep of old trash, discarded and posted rows, and empty drafts.
func (s *Service) Cleanup(ctx context.Context) (int64, error) {
	return s.q.DeleteOld(ctx)
}

// ValidID checks an id made by the browser: a ULID, 26 upper-case characters.
func ValidID(id string) bool {
	if len(id) != 26 {
		return false
	}
	for _, r := range id {
		if !strings.ContainsRune("0123456789ABCDEFGHJKMNPQRSTVWXYZ", r) {
			return false
		}
	}
	return true
}
