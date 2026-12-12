-- name: InsertPostUserTag :exec
INSERT INTO post_user_tags (post_id, user_id, role)
VALUES ($1, $2, $3)
ON CONFLICT (post_id, user_id) DO NOTHING;
