-- name: DeleteAllCloseFriends :exec
DELETE FROM close_friends WHERE user_id = $1;

-- name: InsertCloseFriendsBatch :exec
INSERT INTO close_friends (user_id, friend_id)
SELECT $1, unnest($2::uuid[])
ON CONFLICT DO NOTHING;

-- name: DeleteCloseFriendPair :exec
DELETE FROM close_friends
WHERE (user_id = $1 AND friend_id = $2)
   OR (user_id = $2 AND friend_id = $1);
