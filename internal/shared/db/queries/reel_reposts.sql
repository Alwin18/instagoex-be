-- name: InsertReelRepost :execrows
INSERT INTO reel_reposts (reel_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteReelRepost :execrows
DELETE FROM reel_reposts
WHERE reel_id = $1 AND user_id = $2;
