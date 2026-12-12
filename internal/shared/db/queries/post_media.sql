-- name: CreatePostMedia :exec
INSERT INTO post_media (post_id, media_id, sort_order, alt_text)
VALUES ($1, $2, $3, $4);
