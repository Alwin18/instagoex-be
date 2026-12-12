-- name: UpsertStoryPollVote :exec
INSERT INTO story_poll_votes (poll_id, user_id, option_id)
VALUES ($1, $2, $3)
ON CONFLICT (poll_id, user_id) DO UPDATE
SET option_id = EXCLUDED.option_id, created_at = NOW();

-- name: CountPollVotesByOption :many
SELECT option_id, COUNT(*)::bigint AS votes_count
FROM story_poll_votes
WHERE poll_id = $1
GROUP BY option_id;

-- name: GetUserPollVotesBatch :many
SELECT poll_id, option_id
FROM story_poll_votes
WHERE user_id = $1 AND poll_id = ANY($2::uuid[]);
