-- name: DeleteExpiredNotes :execrows
DELETE FROM notes
WHERE expires_at <= NOW();

-- name: UpsertNote :one
INSERT INTO notes (user_id, content, music_title, expires_at)
VALUES ($1, $2, $3, NOW() + INTERVAL '24 hours')
ON CONFLICT (user_id) DO UPDATE
SET content = EXCLUDED.content,
    music_title = EXCLUDED.music_title,
    expires_at = NOW() + INTERVAL '24 hours',
    updated_at = NOW()
RETURNING user_id, content, music_title, expires_at, created_at, updated_at;

-- name: DeleteMyNote :exec
DELETE FROM notes WHERE user_id = $1;
