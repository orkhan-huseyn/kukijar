-- name: Save :exec
INSERT INTO saves (user_id, post_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: Unsave :exec
DELETE FROM saves WHERE user_id = $1 AND post_id = $2;

-- name: SavedAmong :many
SELECT post_id FROM saves WHERE user_id = $1 AND post_id = ANY(sqlc.arg(post_ids)::text[]);

-- name: PostExists :one
SELECT EXISTS (SELECT 1 FROM posts WHERE id = $1);
