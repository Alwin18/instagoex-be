-- name: CreateStoryPoll :one
INSERT INTO story_polls (story_id, question, options)
VALUES ($1, $2, $3)
RETURNING id, story_id, question, options;

-- name: GetStoryPollByStoryID :one
SELECT id, story_id, question, options
FROM story_polls
WHERE story_id = $1;
