-- name: GetUser :one
SELECT * FROM users WHERE id = $1;

-- name: GetUserByHandle :one
SELECT * FROM users WHERE handle = $1;

-- name: CreateUser :one
INSERT INTO users (id, handle, display_name, color)
VALUES ($1, $2, $3, $4)
RETURNING *;
