-- name: UpsertDirectConversation :one
INSERT INTO conversations (direct_pair_key)
VALUES ($1)
ON CONFLICT (direct_pair_key) DO UPDATE
SET updated_at = NOW()
RETURNING id;

-- name: UpdateConversationLastMessage :exec
UPDATE conversations
SET last_message_id = $2,
    last_message_at = $3,
    updated_at = NOW()
WHERE id = $1;
