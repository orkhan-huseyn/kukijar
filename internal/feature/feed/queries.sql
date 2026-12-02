-- name: Feed :many
-- Posts from followed tracks (or all tracks of all-followed authors), newest first, keyset on (created_at, id).
SELECT sqlc.embed(posts), sqlc.embed(users), t.title AS track_title, t.slug AS track_slug, c.body_html
FROM posts
JOIN users ON users.id = posts.author_id
JOIN tracks t ON t.id = posts.track_id
JOIN chunks c ON c.post_id = posts.id AND c.position = 1
WHERE EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = sqlc.arg(follower_id)
              AND f.author_id = posts.author_id AND (f.track_id IS NULL OR f.track_id = posts.track_id))
  AND (sqlc.arg(track_id)::text = '' OR posts.track_id = sqlc.arg(track_id)::text)
  AND (posts.created_at, posts.id) < (sqlc.arg(before_at)::timestamptz, sqlc.arg(before_id)::text)
ORDER BY posts.created_at DESC, posts.id DESC
LIMIT sqlc.arg(lim);

-- name: Latest :many
-- Everyone's newest posts for signed-out readers. Authors on probation only reach their followers.
SELECT sqlc.embed(posts), sqlc.embed(users), t.title AS track_title, t.slug AS track_slug, c.body_html
FROM posts
JOIN users ON users.id = posts.author_id
JOIN tracks t ON t.id = posts.track_id
JOIN chunks c ON c.post_id = posts.id AND c.position = 1
WHERE NOT users.probation
  AND (posts.created_at, posts.id) < (sqlc.arg(before_at)::timestamptz, sqlc.arg(before_id)::text)
ORDER BY posts.created_at DESC, posts.id DESC
LIMIT sqlc.arg(lim);
