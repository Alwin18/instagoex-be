-- name: UpsertStoryView :exec
INSERT INTO story_views (story_id, viewer_id)
VALUES ($1, $2)
ON CONFLICT (story_id, viewer_id) DO NOTHING;

-- name: SetStoryLike :exec
INSERT INTO story_views (story_id, viewer_id, liked)
VALUES ($1, $2, $3)
ON CONFLICT (story_id, viewer_id) DO UPDATE
SET liked = EXCLUDED.liked;
