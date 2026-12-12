-- name: InsertCommentLike :execrows
INSERT INTO comment_likes (comment_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteCommentLike :execrows
DELETE FROM comment_likes
WHERE comment_id = $1 AND user_id = $2;
