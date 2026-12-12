-- name: DeleteExpiredNotes :execrows
DELETE FROM notes
WHERE expires_at <= NOW();
