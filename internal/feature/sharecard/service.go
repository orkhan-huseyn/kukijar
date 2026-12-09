// Package sharecard draws the image LinkedIn, X and others show when someone shares a post.
// Cards are cached in storage under a key that changes when the post or its author's profile does.
package sharecard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/orkhan-huseyn/kukijar/internal/platform/apperr"
	"github.com/orkhan-huseyn/kukijar/internal/platform/markdown"
)

type Store interface {
	Get(ctx context.Context, path string) ([]byte, error)
	Put(ctx context.Context, path, contentType string, body io.Reader) (string, error)
}

type Service struct {
	q     *Queries
	store Store
}

func NewService(pool *pgxpool.Pool, store Store) *Service {
	return &Service{q: New(pool), store: store}
}

// Version changes whenever a post's card would look different; put it in card URLs so sites refetch.
func Version(postUpdated, profileUpdated time.Time) string {
	return fmt.Sprintf("j%d-%d", postUpdated.Unix(), profileUpdated.Unix()) // "j": kukijar logo, redraws older cards
}

// cardText is the card's big words: the title, or the opening of the first chunk.
func cardText(title, firstHTML string) string {
	if title != "" {
		return title
	}
	return markdown.Excerpt(firstHTML, 220)
}

// PNG returns a post's share card, drawing and caching it on first use.
// shortcut: cards for old versions stay in storage; prune cards/ if storage use matters.
func (s *Service) PNG(ctx context.Context, postID string) ([]byte, error) {
	d, err := s.q.CardData(ctx, postID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	path := "cards/" + d.ID + "-" + Version(d.UpdatedAt, d.ProfileUpdatedAt) + ".png"
	if b, err := s.store.Get(ctx, path); err == nil {
		return b, nil
	}
	c := card{Track: d.TrackTitle, Number: int(d.Number), Text: cardText(d.Title, d.BodyHtml), Name: d.DisplayName, Color: d.Color}
	if d.AvatarPath != nil {
		if b, err := s.store.Get(ctx, *d.AvatarPath); err == nil {
			c.Photo, _ = jpeg.Decode(bytes.NewReader(b)) // undecodable: initials instead
		}
	}
	png, err := render(c)
	if err != nil {
		return nil, err
	}
	if _, err := s.store.Put(ctx, path, "image/png", bytes.NewReader(png)); err != nil {
		slog.Warn("cache share card", "err", err, "post", postID) // still serve it
	}
	return png, nil
}
