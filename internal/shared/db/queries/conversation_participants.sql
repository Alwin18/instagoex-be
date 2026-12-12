-- name: UpsertConversationParticipant :exec
INSERT INTO conversation_participants (conversation_id, user_id, bucket)
VALUES ($1, $2, $3)
ON CONFLICT (conversation_id, user_id) DO NOTHING;

-- name: UpdateParticipantOnNewMessage :exec
UPDATE conversation_participants
SET last_message_at = $3,
    unread_count = unread_count + sqlc.arg('unread_delta')::int
WHERE conversation_id = $1 AND user_id = $2;

-- name: IsConversationParticipant :one
SELECT EXISTS (
    SELECT 1 FROM conversation_participants
    WHERE conversation_id = $1 AND user_id = $2
);

-- name: GetConversationParticipantIDs :many
SELECT user_id
FROM conversation_participants
WHERE conversation_id = $1;

-- name: MarkConversationRead :exec
UPDATE conversation_participants
SET last_read_at = NOW(),
    unread_count = 0
WHERE conversation_id = $1 AND user_id = $2;
