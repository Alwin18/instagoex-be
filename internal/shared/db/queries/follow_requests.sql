-- name: UpsertFollowRequest :one
INSERT INTO follow_requests (requester_id, target_id)
VALUES ($1, $2)
ON CONFLICT (requester_id, target_id) DO UPDATE SET requester_id = EXCLUDED.requester_id
RETURNING id;

-- name: DeleteFollowRequestByPair :execrows
DELETE FROM follow_requests
WHERE requester_id = $1 AND target_id = $2;

-- name: DeleteFollowRequestByIDAndTarget :one
DELETE FROM follow_requests
WHERE id = $1 AND target_id = $2
RETURNING requester_id;
