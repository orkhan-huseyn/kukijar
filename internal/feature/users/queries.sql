-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByHandle :one
SELECT * FROM users WHERE handle = $1;

-- name: CreateUser :one
INSERT INTO users (id, handle, display_name, color)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: SetCanPost :exec
UPDATE users SET can_post = true, invited_by = $2 WHERE id = $1;

-- name: SpendInvite :execrows
UPDATE users SET invites_left = invites_left - 1
WHERE id = $1 AND invites_left > 0 AND can_post AND NOT probation;

-- name: CreateInvite :one
INSERT INTO invites (code, created_by, note) VALUES ($1, $2, $3) RETURNING *;

-- name: GetInvite :one
SELECT sqlc.embed(invites), sqlc.embed(users)
FROM invites JOIN users ON users.id = invites.created_by
WHERE invites.code = $1;

-- name: LockInvite :one
SELECT * FROM invites WHERE code = $1 FOR UPDATE;

-- name: UseInvite :exec
UPDATE invites SET used_by = $2, used_at = now() WHERE code = $1;

-- name: UpdateProfile :one
UPDATE users SET display_name = $2, bio = $3, color = $4, profile_updated_at = now() WHERE id = $1 RETURNING *;

-- name: SetAvatar :exec
UPDATE users SET avatar_path = $2, profile_updated_at = now() WHERE id = $1;
