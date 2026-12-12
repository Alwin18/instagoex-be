-- name: CreateStory :one
INSERT INTO stories (author_id, media_id, music_title, audience)
VALUES ($1, $2, $3, $4)
RETURNING id, author_id, media_id, music_title, audience, expires_at, archived, created_at;

-- name: GetStoryByID :one
SELECT id, author_id, media_id, music_title, audience, expires_at, archived, created_at
FROM stories
WHERE id = $1;

-- name: GetOwnedStoryIDs :many
SELECT id
FROM stories
WHERE author_id = $1 AND id = ANY($2::uuid[]);

-- name: ArchiveExpiredStories :execrows
UPDATE stories
SET archived = TRUE
WHERE archived = FALSE AND expires_at <= NOW();
