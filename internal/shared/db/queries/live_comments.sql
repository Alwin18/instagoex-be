-- name: CreateLiveComment :one
INSERT INTO live_comments (live_id, author_id, content)
VALUES ($1, $2, $3)
RETURNING id, live_id, author_id, content, is_pinned, created_at;

-- name: GetLiveCommentByID :one
SELECT id, live_id, author_id, content, is_pinned, created_at
FROM live_comments
WHERE id = $1;

-- name: UnpinLiveComments :exec
UPDATE live_comments
SET is_pinned = FALSE
WHERE live_id = $1 AND is_pinned = TRUE;

-- name: SetLiveCommentPinned :one
UPDATE live_comments
SET is_pinned = $2
WHERE id = $1
RETURNING id, live_id, author_id, content, is_pinned, created_at;
