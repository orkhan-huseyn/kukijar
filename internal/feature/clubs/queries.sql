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

-- name: LockClub :one
-- Locked so the host's decisions and edits on one read go one at a time.
SELECT * FROM clubs WHERE slug = $1 FOR UPDATE;

-- name: ChapterCount :one
SELECT count(*)::int FROM club_chapters WHERE club_id = $1;

-- name: UserTrust :one
SELECT trust FROM users WHERE id = $1;

-- name: MemberTrack :one
SELECT track_id FROM club_members WHERE club_id = $1 AND user_id = $2;

-- name: MemberCount :one
SELECT count(*)::int FROM club_members WHERE club_id = $1;

-- name: GetRequest :one
SELECT * FROM club_requests WHERE club_id = $1 AND user_id = $2;

-- name: UpsertRequest :exec
-- A declined request becomes pending again; declines stay.
INSERT INTO club_requests (club_id, user_id, answer, track_name, status) VALUES ($1, $2, $3, $4, 'pending')
ON CONFLICT (club_id, user_id) DO UPDATE
SET answer = excluded.answer, track_name = excluded.track_name, status = 'pending', updated_at = now();

-- name: DeletePendingRequest :one
DELETE FROM club_requests WHERE club_id = $1 AND user_id = $2 AND status = 'pending' RETURNING track_name;

-- name: DeclineRequest :execrows
UPDATE club_requests SET status = 'declined', declines = declines + 1, answer = NULL, updated_at = now()
WHERE club_id = $1 AND user_id = $2 AND status = 'pending';

-- name: TrackTopicNames :many
SELECT t.name FROM topics t JOIN track_topics tt ON tt.topic_id = t.id WHERE tt.track_id = $1 ORDER BY t.name;

-- name: DeleteMember :one
DELETE FROM club_members WHERE club_id = $1 AND user_id = $2 RETURNING track_id;

-- name: UnlinkSteps :exec
-- The track becomes a normal track: its owner can edit the roadmap again.
UPDATE roadmap_steps SET chapter_id = NULL WHERE track_id = $1;

-- name: EndClub :exec
UPDATE clubs SET ended_at = now() WHERE id = $1 AND ended_at IS NULL;

-- name: UpdateChapter :exec
UPDATE club_chapters SET position = $2, title = $3 WHERE id = $1;

-- name: DeleteChapterSteps :exec
-- Before DeleteChapters: a step keeps its chapter (ON DELETE RESTRICT).
DELETE FROM roadmap_steps WHERE chapter_id = ANY(sqlc.arg(ids)::text[]);

-- name: DeleteChapters :exec
DELETE FROM club_chapters WHERE id = ANY(sqlc.arg(ids)::text[]);

-- name: SyncSteps :exec
-- Copies the chapter titles and order to every member's steps.
UPDATE roadmap_steps s SET position = ch.position, title = ch.title
FROM club_chapters ch WHERE s.chapter_id = ch.id AND ch.club_id = $1;

-- name: MemberTracks :many
SELECT track_id FROM club_members WHERE club_id = $1;

-- name: BumpRoadmaps :exec
-- A roadmap page open in another tab sees the change.
UPDATE roadmaps SET version = version + 1, updated_at = now()
WHERE track_id IN (SELECT track_id FROM club_members WHERE club_id = $1);
