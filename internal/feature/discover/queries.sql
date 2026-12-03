-- name: Explore :many
-- Tracks for Explore and topic pages, best first by the chosen sort. Authors on probation stay off,
-- and so do the viewer's own tracks.
-- weeks lists which of the last 12 weeks (0 = this week) had a post.
WITH learners AS (
    SELECT tt.topic_id, count(DISTINCT t2.owner_id)::int AS n
    FROM track_topics tt
    JOIN tracks t2 ON t2.id = tt.track_id
    JOIN users u2 ON u2.id = t2.owner_id
    WHERE NOT u2.probation
    GROUP BY tt.topic_id
), ranked AS (
    SELECT t.id, t.slug, t.title, t.status, t.created_at, t.owner_id,
           u.handle, u.display_name, u.color, u.avatar_path,
           array(SELECT DISTINCT floor(extract(epoch FROM now() - p.created_at) / 604800)::int
                 FROM posts p WHERE p.track_id = t.id AND p.created_at > now() - interval '12 weeks')::int[] AS weeks,
           (SELECT count(*) FROM saves s JOIN posts p ON p.id = s.post_id
            WHERE p.track_id = t.id AND s.created_at > now() - interval '30 days')::int AS saves,
           (SELECT count(*) FROM saves s JOIN posts p ON p.id = s.post_id WHERE p.track_id = t.id)::int AS saved,
           (SELECT count(*) FROM posts p WHERE p.track_id = t.id)::int AS posts,
           coalesce((SELECT c.body_html FROM posts p JOIN chunks c ON c.post_id = p.id AND c.position = 1
                     WHERE p.track_id = t.id ORDER BY p.created_at DESC LIMIT 1), '')::text AS latest_html,
           (SELECT count(DISTINCT f.follower_id) FROM follows f
            WHERE f.author_id = t.owner_id AND (f.track_id IS NULL OR f.track_id = t.id)
              AND f.follower_id IN (SELECT m.author_id FROM follows m WHERE m.follower_id = sqlc.arg(viewer)::uuid))::int AS network,
           EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = sqlc.arg(viewer)::uuid AND f.author_id = t.owner_id
                   AND (f.track_id IS NULL OR f.track_id = t.id)) AS following,
           -- the topic shown on the row: the page's topic if it has it, else its first by name
           (SELECT tt.topic_id FROM track_topics tt JOIN topics tp ON tp.id = tt.topic_id WHERE tt.track_id = t.id
            ORDER BY tp.slug = sqlc.arg(topic)::text DESC, tp.name LIMIT 1) AS topic_id
    FROM tracks t
    JOIN users u ON u.id = t.owner_id
    WHERE NOT u.probation
      AND t.owner_id <> sqlc.arg(viewer)::uuid
      AND (sqlc.arg(topic)::text = '' OR EXISTS (
          SELECT 1 FROM track_topics tt JOIN topics tp ON tp.id = tt.topic_id
          WHERE tt.track_id = t.id AND tp.slug = sqlc.arg(topic)::text))
)
SELECT r.id, r.slug, r.title, r.status, r.created_at, r.owner_id, r.handle, r.display_name, r.color, r.avatar_path,
       r.weeks, r.saves, r.saved, r.posts, r.latest_html, r.network, r.following,
       coalesce(tp.slug, '')::text AS topic_slug, coalesce(tp.name, '')::text AS topic_name,
       coalesce(l.n - 1, 0)::int AS others
FROM ranked r
LEFT JOIN topics tp ON tp.id = r.topic_id
LEFT JOIN learners l ON l.topic_id = r.topic_id
WHERE CASE sqlc.arg(sort)::text
        WHEN 'consistent' THEN cardinality(r.weeks) > 0
        WHEN 'saved' THEN r.saves > 0
        WHEN 'network' THEN r.network > 0
        ELSE true END
ORDER BY CASE sqlc.arg(sort)::text
           WHEN 'consistent' THEN cardinality(r.weeks)
           WHEN 'saved' THEN r.saves
           WHEN 'network' THEN r.network
           ELSE 0 END DESC,
         r.created_at DESC
LIMIT sqlc.arg(lim);

-- name: GetTopic :one
SELECT * FROM topics WHERE slug = $1;

-- name: SearchTracks :many
SELECT t.slug, t.title, t.status, u.handle, u.display_name, u.color, u.avatar_path
FROM tracks t JOIN users u ON u.id = t.owner_id
WHERE NOT u.probation AND strpos(lower(t.title), lower(sqlc.arg(q)::text)) > 0
ORDER BY strpos(lower(t.title), lower(sqlc.arg(q)::text)), t.created_at DESC
LIMIT sqlc.arg(lim);

-- name: SearchTopics :many
SELECT tp.slug, tp.name FROM topics tp
WHERE strpos(lower(tp.name), lower(sqlc.arg(q)::text)) > 0
ORDER BY strpos(lower(tp.name), lower(sqlc.arg(q)::text)), tp.name
LIMIT sqlc.arg(lim);

-- name: SearchPeople :many
-- People are findable by name even on probation; only their tracks stay off Explore.
SELECT handle, display_name, color, avatar_path FROM users
WHERE strpos(lower(display_name), lower(sqlc.arg(q)::text)) > 0 OR strpos(lower(handle::text), lower(sqlc.arg(q)::text)) > 0
ORDER BY display_name
LIMIT sqlc.arg(lim);

-- name: TopTopics :many
-- Topics with the most people learning them (people off probation, as Explore counts them).
SELECT tp.slug, tp.name, count(DISTINCT t.owner_id)::int AS learners
FROM topics tp
JOIN track_topics tt ON tt.topic_id = tp.id
JOIN tracks t ON t.id = tt.track_id
JOIN users u ON u.id = t.owner_id
WHERE NOT u.probation
GROUP BY tp.id
ORDER BY learners DESC, tp.name
LIMIT sqlc.arg(lim);
