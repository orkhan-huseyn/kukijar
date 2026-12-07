-- +goose Up
-- One chunk in the editor's format; old chunks are converted by the app at start (posts.Backfill).
ALTER TABLE chunks ADD COLUMN content jsonb;

-- +goose Down
ALTER TABLE chunks DROP COLUMN content;
