-- name: CreateReel :one
INSERT INTO reels (author_id, media_id, caption, category, audio_title)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, author_id, media_id, caption, category, audio_title, likes_count, comments_count, shares_count, reposts_count, created_at, updated_at;

-- name: GetReelByID :one
SELECT id, author_id, media_id, caption, category, audio_title, likes_count, comments_count, shares_count, reposts_count, created_at, updated_at
FROM reels
WHERE id = $1 AND deleted_at IS NULL;

-- name: SoftDeleteReel :execrows
UPDATE reels
SET deleted_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND author_id = $2 AND deleted_at IS NULL;

-- name: AdjustReelCounts :exec
UPDATE reels
SET likes_count = GREATEST(0, likes_count + sqlc.arg('likes_delta')::int),
    comments_count = GREATEST(0, comments_count + sqlc.arg('comments_delta')::int),
    shares_count = GREATEST(0, shares_count + sqlc.arg('shares_delta')::int),
    reposts_count = GREATEST(0, reposts_count + sqlc.arg('reposts_delta')::int),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;
