-- name: InsertPostSave :execrows
INSERT INTO post_saves (post_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeletePostSave :execrows
DELETE FROM post_saves
WHERE post_id = $1 AND user_id = $2;
