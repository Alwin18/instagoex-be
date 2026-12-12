-- name: InsertUserBlock :execrows
INSERT INTO user_blocks (blocker_id, blocked_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteUserBlock :execrows
DELETE FROM user_blocks
WHERE blocker_id = $1 AND blocked_id = $2;

-- name: HasBlockBetween :one
SELECT EXISTS (
    SELECT 1 FROM user_blocks
    WHERE (blocker_id = $1 AND blocked_id = $2)
       OR (blocker_id = $2 AND blocked_id = $1)
);
