-- name: CreateUserFollow :execrows
INSERT INTO user_follows (follower_id, following_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteUserFollow :execrows
DELETE FROM user_follows
WHERE follower_id = $1 AND following_id = $2;

-- name: IsFollowing :one
SELECT EXISTS (
    SELECT 1 FROM user_follows WHERE follower_id = $1 AND following_id = $2
);
