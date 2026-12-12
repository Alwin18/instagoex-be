-- name: InsertHighlightStory :exec
INSERT INTO highlight_stories (highlight_id, story_id, sort_order)
VALUES ($1, $2, $3)
ON CONFLICT (highlight_id, story_id) DO UPDATE
SET sort_order = EXCLUDED.sort_order;
