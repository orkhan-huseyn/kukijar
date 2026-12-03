package discover

import (
	"context"
	"fmt"
	"testing"

	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
	"github.com/orkhan-huseyn/kukilog/internal/platform/db/dbtest"
)

func TestStrip(t *testing.T) {
	sq, n := Strip([]int32{0, 2, 11, 2, 12, -1})
	if n != 3 || !sq[11] || !sq[9] || !sq[0] || sq[10] {
		t.Fatalf("strip: %v %d", sq, n)
	}
}

func TestExploreAndSearch(t *testing.T) {
	pool := dbtest.Pool(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id := func(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }
	// 1 Ann: steady, 2 Bo: saved once, 3 Cy: probation, 4 Di: reader who follows Ann and Bo, 5 Ed: reader who follows Di
	for n, h := range []string{"ann", "boo", "cyd", "dia", "eda"} {
		exec(`INSERT INTO users (id, handle, display_name, color, can_post, probation) VALUES ($1, $2, $3, 'teal', true, $4)`,
			id(n+1), h, "Person "+h, h == "cyd")
	}
	exec(`INSERT INTO topics (id, slug, name) VALUES (1, 'numismatics', 'Numismatics'), (2, 'gpus', 'GPUs')`)
	for _, tr := range [][3]any{{"ta", id(1), 1}, {"tb", id(2), 1}, {"tc", id(3), 1}, {"tb2", id(2), 2}} {
		exec(`INSERT INTO tracks (id, owner_id, slug, title) VALUES ($1, $2, $1, 'Coins ' || $1)`, tr[0], tr[1])
		exec(`INSERT INTO track_topics VALUES ($1, $2)`, tr[0], tr[2])
	}
	for w := range 5 { // Ann posted in 5 different weeks
		exec(`INSERT INTO posts (id, author_id, track_id, created_at) VALUES ($1, $2, 'ta', now() - $3 * interval '1 week')`, fmt.Sprint("pa", w), id(1), w)
	}
	exec(`INSERT INTO posts (id, author_id, track_id) VALUES ('pb', $1, 'tb'), ('pc', $2, 'tc')`, id(2), id(3))
	exec(`INSERT INTO saves (user_id, post_id) VALUES ($1, 'pb')`, id(4))
	exec(`INSERT INTO follows (id, follower_id, author_id, track_id) VALUES ('f1', $1, $2, NULL), ('f2', $1, $3, 'tb'), ('f3', $4, $1, NULL)`,
		id(4), id(1), id(2), id(5))

	s := NewService(pool)
	ids := func(sort, topic string, a *auth.Actor) []string {
		t.Helper()
		rows, err := s.Explore(ctx, a, sort, topic)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.ID)
		}
		return out
	}
	if got := fmt.Sprint(ids("consistent", "", nil)); got != "[ta tb]" {
		t.Errorf("consistent = %s", got) // tc's author is on probation; tb2 never posted
	}
	if got := fmt.Sprint(ids("saved", "", nil)); got != "[tb]" {
		t.Errorf("saved = %s", got)
	}
	if got := fmt.Sprint(ids("network", "", &auth.Actor{UserID: id(5)})); got != "[tb ta]" {
		t.Errorf("network = %s", got)
	}
	if got := ids("network", "", nil); got != nil {
		t.Errorf("signed-out network = %v", got)
	}
	if got := fmt.Sprint(ids("new", "gpus", nil)); got != "[tb2]" {
		t.Errorf("topic = %s", got)
	}

	rows, _ := s.Explore(ctx, &auth.Actor{UserID: id(4)}, "consistent", "")
	if r := rows[0]; r.ID != "ta" || len(r.Weeks) != 5 || !r.Following || r.TopicSlug != "numismatics" || r.Others != 1 {
		t.Errorf("ann's row: %+v", r) // Bo is the other Numismatics learner; Cy is on probation
	}
	if rows[1].Following != true {
		t.Errorf("di follows tb: %+v", rows[1])
	}
	if got := fmt.Sprint(ids("consistent", "", &auth.Actor{UserID: id(1)})); got != "[tb]" {
		t.Errorf("ann sees her own track: %s", got)
	}

	res, err := s.Search(ctx, " COINS T")
	if err != nil || len(res.Tracks) != 3 || len(res.People) != 0 {
		t.Fatalf("search tracks: %+v %v", res, err)
	}
	res, _ = s.Search(ctx, "cyd")
	if len(res.People) != 1 || len(res.Tracks) != 0 {
		t.Fatalf("search people: %+v", res)
	}
	res, _ = s.Search(ctx, "gpu")
	if len(res.Topics) != 1 || res.Topics[0].Slug != "gpus" {
		t.Fatalf("search topics: %+v", res)
	}
}
