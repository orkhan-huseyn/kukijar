-- name: InsertImage :exec
INSERT INTO post_images (id, owner_id, storage_path, width, height) VALUES ($1, $2, $3, $4, $5);
