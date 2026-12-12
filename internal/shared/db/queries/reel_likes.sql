-- name: InsertReelLike :execrows
INSERT INTO reel_likes (reel_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteReelLike :execrows
DELETE FROM reel_likes
WHERE reel_id = $1 AND user_id = $2;
