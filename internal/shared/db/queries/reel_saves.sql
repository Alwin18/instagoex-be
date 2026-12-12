-- name: InsertReelSave :execrows
INSERT INTO reel_saves (reel_id, user_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteReelSave :execrows
DELETE FROM reel_saves
WHERE reel_id = $1 AND user_id = $2;
