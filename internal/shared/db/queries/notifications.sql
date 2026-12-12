-- name: UpsertToggleNotification :exec
INSERT INTO notifications (recipient_id, actor_id, notif_type, post_id, reel_id, comment_id, story_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (recipient_id, actor_id, notif_type, post_id, reel_id, comment_id, story_id)
WHERE notif_type IN ('like', 'repost', 'follow', 'follow_request')
DO UPDATE SET is_read = FALSE, created_at = NOW();

-- name: CreateEventNotification :exec
INSERT INTO notifications (recipient_id, actor_id, notif_type, post_id, reel_id, comment_id, story_id)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: DeleteToggleNotification :exec
DELETE FROM notifications
WHERE recipient_id = $1
  AND actor_id = $2
  AND notif_type = $3
  AND post_id IS NOT DISTINCT FROM sqlc.narg('post_id')::uuid
  AND reel_id IS NOT DISTINCT FROM sqlc.narg('reel_id')::uuid
  AND comment_id IS NOT DISTINCT FROM sqlc.narg('comment_id')::uuid
  AND story_id IS NOT DISTINCT FROM sqlc.narg('story_id')::uuid;

-- name: MarkNotificationsReadByIDs :exec
UPDATE notifications
SET is_read = TRUE
WHERE recipient_id = $1 AND id = ANY($2::uuid[]) AND is_read = FALSE;

-- name: MarkAllNotificationsRead :exec
UPDATE notifications
SET is_read = TRUE
WHERE recipient_id = $1 AND is_read = FALSE;

-- name: CountUnreadNotifications :one
SELECT COUNT(*)
FROM notifications
WHERE recipient_id = $1 AND is_read = FALSE;
