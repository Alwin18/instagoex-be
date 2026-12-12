-- name: CreatePost :one
INSERT INTO posts (
    author_id, caption, hashtags, category, location, music_title,
    filter_id, filter_intensity, audience, hide_like_count, status
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, author_id, caption, hashtags, category, location, music_title, filter_id, filter_intensity, audience, hide_like_count, status, likes_count, comments_count, shares_count, reposts_count, created_at, updated_at;

-- name: GetPostByID :one
SELECT id, author_id, caption, hashtags, category, location, music_title, filter_id, filter_intensity, audience, hide_like_count, status, likes_count, comments_count, shares_count, reposts_count, created_at, updated_at
FROM posts
WHERE id = $1 AND deleted_at IS NULL;

-- name: SoftDeletePost :one
UPDATE posts
SET deleted_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND author_id = $2 AND deleted_at IS NULL
RETURNING status, hashtags;

-- name: AdjustPostCounts :exec
UPDATE posts
SET likes_count = GREATEST(0, likes_count + sqlc.arg('likes_delta')::int),
    comments_count = GREATEST(0, comments_count + sqlc.arg('comments_delta')::int),
    shares_count = GREATEST(0, shares_count + sqlc.arg('shares_delta')::int),
    reposts_count = GREATEST(0, reposts_count + sqlc.arg('reposts_delta')::int),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;
