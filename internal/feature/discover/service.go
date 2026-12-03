// Package discover helps people find tracks to follow: Explore sorts, topic pages and search.
// Topics are only for discovery; they never put posts in anyone's feed.
package discover

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orkhan-huseyn/kukilog/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukilog/internal/platform/auth"
)

const (
	listSize   = 30 // shortcut: no paging; add a cursor once a sort has more than this many tracks
	searchSize = 10
	nobody     = "00000000-0000-0000-0000-000000000000"
)

// Sorts are Explore's tabs, in display order. The first is the default.
var Sorts = []string{"consistent", "saved", "network", "new"}

type Service struct{ q *Queries }

func NewService(pool *pgxpool.Pool) *Service { return &Service{q: New(pool)} }

// Explore lists tracks by sort, optionally only one topic (by slug). "network" needs a signed-in actor
// and is empty without one.
func (s *Service) Explore(ctx context.Context, actor *auth.Actor, sort, topic string) ([]ExploreRow, error) {
	if !slices.Contains(Sorts, sort) {
		return nil, apperr.ErrNotFound
	}
	viewer := nobody
	if actor != nil {
		viewer = actor.UserID
	} else if sort == "network" {
		return nil, nil
	}
	return s.q.Explore(ctx, ExploreParams{Viewer: viewer, Topic: topic, Sort: sort, Lim: listSize})
}

// TopTopics lists the n topics with the most people learning them.
func (s *Service) TopTopics(ctx context.Context, n int32) ([]TopTopicsRow, error) {
	return s.q.TopTopics(ctx, n)
}

func (s *Service) Topic(ctx context.Context, slug string) (*Topic, error) {
	t, err := s.q.GetTopic(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrNotFound
	}
	return &t, err
}

type Results struct {
	Tracks []SearchTracksRow
	Topics []SearchTopicsRow
	People []SearchPeopleRow
}

func (r Results) Empty() bool { return len(r.Tracks)+len(r.Topics)+len(r.People) == 0 }

// Search finds tracks, topics and people whose names contain q, ignoring case.
func (s *Service) Search(ctx context.Context, q string) (r Results, err error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return r, nil
	}
	if rs := []rune(q); len(rs) > 100 {
		q = string(rs[:100])
	}
	if r.Tracks, err = s.q.SearchTracks(ctx, SearchTracksParams{Q: q, Lim: searchSize}); err != nil {
		return r, err
	}
	if r.Topics, err = s.q.SearchTopics(ctx, SearchTopicsParams{Q: q, Lim: searchSize}); err != nil {
		return r, err
	}
	r.People, err = s.q.SearchPeople(ctx, SearchPeopleParams{Q: q, Lim: searchSize})
	return r, err
}

// Strip turns the weeks that had a post (0 = this week) into 12 squares, oldest first.
func Strip(weeks []int32) (squares [12]bool, active int) {
	for _, w := range weeks {
		if w >= 0 && w < 12 && !squares[11-w] {
			squares[11-w] = true
			active++
		}
	}
	return squares, active
}
