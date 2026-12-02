-- name: InsertImage :exec
INSERT INTO post_images (id, owner_id, storage_path, width, height) VALUES ($1, $2, $3, $4, $5);

-- name: CountAvatarUploads :one
SELECT count(*) FROM avatar_uploads WHERE user_id = $1 AND created_at > now() - interval '24 hours';

-- name: InsertAvatarUpload :exec
INSERT INTO avatar_uploads (user_id) VALUES ($1);
