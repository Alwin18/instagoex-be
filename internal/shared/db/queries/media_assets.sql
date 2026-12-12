-- name: CreateMediaAsset :one
INSERT INTO media_assets (id, owner_id, kind, mime_type, raw_key, width, height, duration_ms, size_bytes, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'pending')
RETURNING id, owner_id, kind, mime_type, raw_key, processed_key, poster_key, width, height, duration_ms, size_bytes, status, created_at, updated_at;

-- name: GetMediaAssetByID :one
SELECT id, owner_id, kind, mime_type, raw_key, processed_key, poster_key, width, height, duration_ms, size_bytes, status, created_at, updated_at
FROM media_assets
WHERE id = $1;

-- name: MarkMediaAssetReady :one
UPDATE media_assets
SET status = 'ready',
    processed_key = $3,
    size_bytes = $4,
    updated_at = NOW()
WHERE id = $1 AND owner_id = $2
RETURNING id, owner_id, kind, mime_type, raw_key, processed_key, poster_key, width, height, duration_ms, size_bytes, status, created_at, updated_at;

-- name: GetReadyOwnedMediaIDs :many
SELECT id
FROM media_assets
WHERE owner_id = $1 AND status = 'ready' AND id = ANY($2::uuid[]);

-- name: UpdateMediaProcessed :exec
UPDATE media_assets
SET processed_key = $2,
    poster_key = $3,
    status = 'ready',
    updated_at = NOW()
WHERE id = $1;

-- name: DeleteStalePendingMedia :execrows
DELETE FROM media_assets
WHERE status = 'pending' AND created_at < NOW() - INTERVAL '1 hour';
