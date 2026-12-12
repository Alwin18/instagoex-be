-- name: InsertPostRepost :execrows
INSERT INTO post_reposts (post_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeletePostRepost :execrows
DELETE FROM post_reposts
WHERE post_id = $1 AND user_id = $2;
