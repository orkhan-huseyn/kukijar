-- name: ListFollowsOfAuthor :many
SELECT track_id FROM follows WHERE follower_id = $1 AND author_id = $2;

-- name: DeleteFollowsOfAuthor :exec
DELETE FROM follows WHERE follower_id = $1 AND author_id = $2;

-- name: InsertFollow :exec
INSERT INTO follows (id, follower_id, author_id, track_id) VALUES ($1, $2, $3, $4)
ON CONFLICT DO NOTHING;

-- name: TrackOwner :one
SELECT owner_id FROM tracks WHERE id = $1;

-- name: TrackIDsOfOwner :many
SELECT id FROM tracks WHERE owner_id = $1 ORDER BY created_at;

-- name: DismissPrompt :exec
UPDATE follow_prompts SET dismissed_at = now() WHERE follower_id = $1 AND track_id = $2;

-- name: FollowedTracks :many
-- Every track the follower sees in their feed, for the sidebar and filter chips.
SELECT t.id, t.slug, t.title, t.status, u.handle, u.display_name, u.color
FROM tracks t JOIN users u ON u.id = t.owner_id
WHERE EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = $1 AND f.author_id = t.owner_id
              AND (f.track_id IS NULL OR f.track_id = t.id))
ORDER BY u.display_name, t.created_at;

-- name: PendingPrompts :many
SELECT t.id, t.title, t.slug, u.handle, u.display_name
FROM follow_prompts p JOIN tracks t ON t.id = p.track_id JOIN users u ON u.id = t.owner_id
WHERE p.follower_id = $1 AND p.dismissed_at IS NULL
ORDER BY p.created_at DESC;
