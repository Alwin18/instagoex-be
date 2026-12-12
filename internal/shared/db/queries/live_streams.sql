-- name: CreateLiveStream :one
INSERT INTO live_streams (host_id, title, playback_url)
VALUES ($1, $2, $3)
RETURNING id, host_id, title, playback_url, status, viewer_count, started_at, ended_at;

-- name: GetLiveStreamByID :one
SELECT id, host_id, title, playback_url, status, viewer_count, started_at, ended_at
FROM live_streams
WHERE id = $1;

-- name: EndLiveStream :one
UPDATE live_streams
SET status = 'ended',
    ended_at = NOW()
WHERE id = $1 AND host_id = $2 AND status = 'live'
RETURNING id, host_id, title, playback_url, status, viewer_count, started_at, ended_at;
