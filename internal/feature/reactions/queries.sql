-- name: PostAuthor :one
SELECT author_id FROM posts WHERE id = $1;

-- name: Trust :one
SELECT trust FROM users WHERE id = $1;

-- name: Upsert :exec
INSERT INTO reactions (user_id, post_id, kind, slop_reason, weight) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, post_id) DO UPDATE
SET kind = EXCLUDED.kind, slop_reason = EXCLUDED.slop_reason, weight = EXCLUDED.weight, created_at = now();

-- name: Delete :exec
DELETE FROM reactions WHERE user_id = $1 AND post_id = $2;

-- name: Weights :many
-- Summed weight per kind for each post; never leaves the service as a number.
SELECT post_id, kind, sum(weight)::real AS weight
FROM reactions WHERE post_id = ANY(sqlc.arg(post_ids)::text[])
GROUP BY post_id, kind;

-- name: Mine :many
SELECT post_id, kind FROM reactions WHERE user_id = $1 AND post_id = ANY(sqlc.arg(post_ids)::text[]);

-- name: SetFolded :execrows
UPDATE posts SET folded = $2 WHERE id = $1 AND folded <> $2;

-- name: SlopReasons :many
SELECT slop_reason, created_at FROM reactions WHERE post_id = $1 AND kind = 'slop' ORDER BY created_at;
