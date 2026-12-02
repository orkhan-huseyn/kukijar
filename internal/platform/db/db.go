package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open returns a small pool; Supabase's pooler in session mode caps connections.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 4
	return pgxpool.NewWithConfig(ctx, cfg)
}
