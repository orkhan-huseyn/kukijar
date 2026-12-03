package users

import (
	"context"
	"fmt"
	"testing"

	"github.com/orkhan-huseyn/kukilog/internal/platform/db/dbtest"
)

func TestProbation(t *testing.T) {
	pool := dbtest.Pool(t)
	s := NewService(pool)
	ctx := context.Background()
	id := func(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-00000000000%d", n) }
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// 1 inviter, 2 new member on probation, 3-5 readers
	for n := 1; n <= 5; n++ {
		exec(`INSERT INTO users (id, handle, display_name, color) VALUES ($1, $2, 'X', 'teal')`, id(n), fmt.Sprint("user", n))
	}
	exec(`UPDATE users SET invited_by = $1, can_post = true, probation = true WHERE id = $2`, id(1), id(2))

	p, err := s.Probation(ctx, id(2))
	if err != nil || p != (Probation{DaysLeft: 7}) {
		t.Fatalf("no posts yet: %+v %v", p, err)
	}

	exec(`INSERT INTO tracks (id, owner_id, slug, title) VALUES ('t', $1, 't', 'T')`, id(2))
	exec(`INSERT INTO posts (id, author_id, track_id, created_at) VALUES ('a', $1, 't', now() - interval '8 days'), ('b', $1, 't', now())`, id(2))
	exec(`INSERT INTO reactions (user_id, post_id, kind, weight) VALUES ($1, 'a', 'insight', 1), ($2, 'a', 'sweet', 1), ($3, 'b', 'curious', 1)`, id(1), id(3), id(4))
	exec(`INSERT INTO reactions (user_id, post_id, kind, slop_reason, weight) VALUES ($1, 'b', 'slop', 'filler text', 1)`, id(5))
	if p, _ = s.Probation(ctx, id(2)); p != (Probation{People: 2, Posts: 2}) {
		t.Fatalf("inviter and slop must not count: %+v", p)
	}

	exec(`INSERT INTO saves (user_id, post_id) VALUES ($1, 'b')`, id(5))
	exec(`UPDATE posts SET folded = true WHERE id = 'b'`)
	if p, _ = s.Probation(ctx, id(2)); p != (Probation{People: 3, Posts: 2, Folded: true}) || !p.PeopleOK() || !p.PostsOK() || !p.WeekOK() {
		t.Fatalf("a save counts: %+v", p)
	}
}
