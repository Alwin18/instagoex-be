-- name: UpsertMessageReaction :exec
INSERT INTO message_reactions (message_id, user_id, emoji)
VALUES ($1, $2, $3)
ON CONFLICT (message_id, user_id) DO UPDATE
SET emoji = EXCLUDED.emoji, created_at = NOW();

-- name: DeleteMessageReaction :execrows
DELETE FROM message_reactions
WHERE message_id = $1 AND user_id = $2 AND emoji = $3;

-- name: GetMessageReactionsBatch :many
SELECT
    message_id,
    emoji,
    COUNT(*)::bigint AS count,
    BOOL_OR(user_id = sqlc.arg('viewer_id')::uuid) AS user_reacted
FROM message_reactions
WHERE message_id = ANY(sqlc.arg('message_ids')::uuid[])
GROUP BY message_id, emoji;
