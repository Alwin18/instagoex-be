-- name: InsertPostLike :execrows
INSERT INTO post_likes (post_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeletePostLike :execrows
DELETE FROM post_likes
WHERE post_id = $1 AND user_id = $2;
