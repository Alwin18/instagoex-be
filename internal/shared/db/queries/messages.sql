-- name: CreateMessage :one
INSERT INTO messages (conversation_id, sender_id, msg_type, body, media_id, shared_post_id, shared_reel_id, story_id, reply_to_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id, conversation_id, sender_id, msg_type, body, media_id, shared_post_id, shared_reel_id, story_id, reply_to_id, created_at;

-- name: GetMessageByID :one
SELECT id, conversation_id, sender_id, msg_type, body, media_id, shared_post_id, shared_reel_id, story_id, reply_to_id, created_at
FROM messages
WHERE id = $1;
