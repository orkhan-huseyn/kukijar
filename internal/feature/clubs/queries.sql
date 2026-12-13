-- name: LockHost :one
-- Locked so two tabs can't both start a read.
SELECT probation, trust FROM users WHERE id = $1 FOR UPDATE;

-- name: OpenClubsOfHost :many
-- Reads the host hasn't ended early; Go decides which are still on by their schedule.
SELECT sqlc.embed(c), (SELECT count(*) FROM club_chapters ch WHERE ch.club_id = c.id)::int AS chapters
FROM clubs c WHERE c.host_id = $1 AND c.ended_at IS NULL;

-- name: ClubSlugsLike :many
SELECT slug FROM clubs WHERE slug = $1 OR slug LIKE $1 || '-%';

-- name: InsertClub :one
INSERT INTO clubs (id, slug, host_id, title, authors, isbn, cover_path, question, starts_on, pace_days, cap)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: InsertChapter :exec
INSERT INTO club_chapters (id, club_id, position, title) VALUES ($1, $2, $3, $4);

-- name: Chapters :many
SELECT * FROM club_chapters WHERE club_id = $1 ORDER BY position;

-- name: ClubBySlug :one
SELECT * FROM clubs WHERE slug = $1;

-- name: CreateRoadmap :exec
INSERT INTO roadmaps (track_id) VALUES ($1);

-- name: InsertChapterStep :exec
INSERT INTO roadmap_steps (id, track_id, position, title, chapter_id) VALUES ($1, $2, $3, $4, $5);

-- name: InsertMember :exec
INSERT INTO club_members (club_id, user_id, track_id) VALUES ($1, $2, $3);

-- name: ClubOfTrack :one
-- The club a member's track belongs to; no rows for any other track.
SELECT c.* FROM clubs c JOIN club_members m ON m.club_id = c.id WHERE m.track_id = $1;

-- name: StepChapter :one
-- The chapter position of a step; 0 when the step has no chapter.
SELECT COALESCE(ch.position, 0)::int FROM roadmap_steps s LEFT JOIN club_chapters ch ON ch.id = s.chapter_id WHERE s.id = $1;
