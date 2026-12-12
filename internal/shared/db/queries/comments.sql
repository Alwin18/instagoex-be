-- name: CreateComment :one
INSERT INTO comments (post_id, reel_id, author_id, parent_id, content, gif_url)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, post_id, reel_id, author_id, parent_id, content, gif_url, is_pinned, likes_count, created_at, updated_at;

-- name: GetCommentByID :one
SELECT id, post_id, reel_id, author_id, parent_id, content, gif_url, is_pinned, likes_count, created_at, updated_at
FROM comments
WHERE id = $1 AND deleted_at IS NULL;

-- name: UnpinPostComments :exec
UPDATE comments
SET is_pinned = FALSE,
    updated_at = NOW()
WHERE post_id = $1 AND is_pinned = TRUE AND deleted_at IS NULL;

-- name: UnpinReelComments :exec
UPDATE comments
SET is_pinned = FALSE,
    updated_at = NOW()
WHERE reel_id = $1 AND is_pinned = TRUE AND deleted_at IS NULL;

-- name: SetCommentPinned :one
UPDATE comments
SET is_pinned = $2,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL AND parent_id IS NULL
RETURNING id, post_id, reel_id, is_pinned, updated_at;

-- name: SoftDeleteCommentTree :execrows
UPDATE comments
SET deleted_at = NOW(),
    is_pinned = FALSE,
    updated_at = NOW()
WHERE (id = $1 OR parent_id = $1) AND deleted_at IS NULL;

-- name: AdjustCommentLikesCount :exec
UPDATE comments
SET likes_count = GREATEST(0, likes_count + $2),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;
