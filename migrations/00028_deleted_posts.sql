-- +goose Up
-- A deleted kuki leaves posts at once, so no read needs a filter. Its rows wait here for Undo; the daily cron
-- removes them after a day. created_at keeps it in the author's daily count.
CREATE TABLE deleted_posts (
    id         text PRIMARY KEY,
    author_id  uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL,
    deleted_at timestamptz NOT NULL DEFAULT now(),
    data       jsonb NOT NULL -- the post, its chunks, reactions, saves, notifications and picture ids
);
CREATE INDEX deleted_posts_author_created ON deleted_posts (author_id, created_at);

ALTER TABLE deleted_posts ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE deleted_posts;
