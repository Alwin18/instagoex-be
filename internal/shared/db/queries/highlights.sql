-- name: CreateHighlight :one
INSERT INTO highlights (user_id, title, cover_media_id, sort_order)
VALUES ($1, $2, $3, $4)
RETURNING id, user_id, title, cover_media_id, sort_order, created_at, updated_at;

-- name: GetHighlightByID :one
SELECT id, user_id, title, cover_media_id, sort_order, created_at, updated_at
FROM highlights
WHERE id = $1;
