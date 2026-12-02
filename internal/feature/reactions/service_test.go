package reactions

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	"github.com/orkhan-huseyn/kukilog/internal/platform/db/dbtest"
)

func TestSummarize(t *testing.T) {
	got := summarize(map[string]float32{"insight": 1, "real": 2.5, "learned": 1, "curious": 0.3})
	if len(got.Top) != 3 || got.Top[0].ID != "real" || got.Top[1].ID != "insight" || got.Top[2].ID != "learned" || got.Text != "Mostly real work" {
		t.Fatalf("summary: %+v", got)
	}
	if empty := summarize(map[string]float32{}); empty.Text != "" || len(empty.Top) != 0 {
		t.Fatalf("empty: %+v", empty)
	}
}

func TestReactAndFold(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	s := NewService(pool)
	users := make([]*auth.Actor, 5)
	for i := range users {
		users[i] = &auth.Actor{UserID: fmt.Sprintf("00000000-0000-0000-0000-00000000000%d", i)}
		pool.Exec(ctx, `INSERT INTO users (id, handle, display_name, color, can_post) VALUES ($1, $2, 'U', 'blue', true)`,
			users[i].UserID, fmt.Sprintf("user%d", i))
	}
	author := users[0]
	pool.Exec(ctx, `INSERT INTO tracks (id, owner_id, slug, title) VALUES ('t1', $1, 't', 'T')`, author.UserID)
	pool.Exec(ctx, `INSERT INTO posts (id, author_id, track_id) VALUES ('p1', $1, 't1')`, author.UserID)
	folded := func() (f bool) {
		pool.QueryRow(ctx, `SELECT folded FROM posts WHERE id = 'p1'`).Scan(&f)
		return f
	}

	var ve *apperr.ValidationError
	if err := s.React(ctx, author, "p1", "real", ""); !errors.As(err, &ve) {
		t.Fatalf("author reacted to own post: %v", err)
	}
	if err := s.React(ctx, users[1], "p1", "slop", "bad"); !errors.As(err, &ve) {
		t.Fatalf("slop without a real reason: %v", err)
	}
	if err := s.React(ctx, users[1], "p1", "nope", ""); !errors.As(err, &ve) {
		t.Fatalf("unknown kind: %v", err)
	}
	if err := s.React(ctx, users[1], "missing", "real", ""); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("missing post: %v", err)
	}

	// Two slops out of two reactions, but total weight 2 < 3: not folded yet.
	s.React(ctx, users[1], "p1", "slop", "copied from the docs")
	s.React(ctx, users[2], "p1", "slop", "no actual learning here")
	if folded() {
		t.Fatal("folded below the minimum weight")
	}
	s.React(ctx, users[3], "p1", "slop", "same as above")
	if !folded() {
		t.Fatal("3 of 3 slop should fold")
	}
	// A trusted reader's Real work outweighs the slop: unfolds.
	pool.Exec(ctx, `UPDATE users SET trust = 2.0 WHERE id = $1`, users[4].UserID)
	s.React(ctx, users[4], "p1", "real", "")
	s.React(ctx, users[3], "p1", "insight", "") // changing a reaction replaces it
	if folded() {
		t.Fatal("slop 2 of 5 should not fold")
	}

	sums, err := s.Summaries(ctx, users[4], []string{"p1", "p2"})
	if err != nil {
		t.Fatal(err)
	}
	if got := sums["p1"]; got.Text != "Mostly real work" || len(got.Top) != 2 || got.Mine == nil || got.Mine.ID != "real" {
		t.Fatalf("summary: %+v", got)
	}
	if got := sums["p2"]; got.Text != "" || got.Mine != nil {
		t.Fatalf("no reactions: %+v", got)
	}
	if err := s.Remove(ctx, users[4], "p1"); err != nil {
		t.Fatal(err)
	}
	if sums, _ := s.Summaries(ctx, users[4], []string{"p1"}); sums["p1"].Mine != nil || sums["p1"].Text != "Mostly insightful" {
		t.Fatalf("after remove: %+v", sums["p1"])
	}
	if !folded() {
		t.Fatal("slop 2 of 3 after removal should fold again")
	}
}
