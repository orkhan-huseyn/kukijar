-- name: CreatePost :one
INSERT INTO posts (id, author_id, track_id) VALUES ($1, $2, $3) RETURNING *;

-- name: InsertChunk :exec
INSERT INTO chunks (post_id, position, body_md, body_html) VALUES ($1, $2, $3, $4);

-- name: CountPostsSince :one
SELECT count(*) FROM posts WHERE author_id = $1 AND created_at > $2;

-- name: GetPost :one
SELECT sqlc.embed(posts), sqlc.embed(users), sqlc.embed(tracks),
       (SELECT count(*) FROM posts p2 WHERE p2.track_id = posts.track_id AND p2.created_at <= posts.created_at)::int AS number
FROM posts
JOIN users ON users.id = posts.author_id
JOIN tracks ON tracks.id = posts.track_id
WHERE posts.id = $1;

-- name: ListChunks :many
SELECT * FROM chunks WHERE post_id = $1 ORDER BY position;

-- name: Neighbor :one
-- The post right before (dir = -1) or after (dir = 1) this one in its track.
SELECT p.id, c.body_html
FROM posts p JOIN chunks c ON c.post_id = p.id AND c.position = 1
WHERE p.track_id = sqlc.arg(track_id)
  AND CASE WHEN sqlc.arg(dir)::int < 0 THEN (p.created_at, p.id) < (sqlc.arg(created_at)::timestamptz, sqlc.arg(id)::text)
           ELSE (p.created_at, p.id) > (sqlc.arg(created_at)::timestamptz, sqlc.arg(id)::text) END
ORDER BY CASE WHEN sqlc.arg(dir)::int < 0 THEN p.created_at END DESC,
         CASE WHEN sqlc.arg(dir)::int >= 0 THEN p.created_at END ASC
LIMIT 1;

-- name: ListTrackPosts :many
-- Newest first, keyset on (created_at, id).
SELECT sqlc.embed(posts), sqlc.embed(users), c.body_html
FROM posts
JOIN users ON users.id = posts.author_id
JOIN chunks c ON c.post_id = posts.id AND c.position = 1
WHERE posts.track_id = sqlc.arg(track_id)
  AND (posts.created_at, posts.id) < (sqlc.arg(before_at)::timestamptz, sqlc.arg(before_id)::text)
ORDER BY posts.created_at DESC, posts.id DESC
LIMIT sqlc.arg(lim);

-- name: GetTrackOwner :one
SELECT owner_id FROM tracks WHERE id = $1;

-- name: GetPostAuthor :one
SELECT author_id FROM posts WHERE id = $1;

-- name: DeleteChunks :exec
DELETE FROM chunks WHERE post_id = $1;

-- name: TouchPost :exec
UPDATE posts SET updated_at = now() WHERE id = $1;
