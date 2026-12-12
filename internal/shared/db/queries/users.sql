-- name: CreateUser :one
INSERT INTO users (username, full_name, email, password_hash)
VALUES ($1, $2, LOWER(sqlc.arg('email')::text), $3)
RETURNING id, username, full_name, email, avatar_media_id, is_private, created_at;

-- name: GetUserByID :one
SELECT id,
       username,
       full_name,
       email,
       password_hash,
       bio,
       website,
       avatar_media_id,
       is_private,
       is_verified,
       posts_count,
       followers_count,
       following_count,
       created_at,
       updated_at
FROM users
WHERE id = $1;

-- name: GetUserByIdentifier :one
SELECT id, username, full_name, email, password_hash, avatar_media_id, is_private
FROM users
WHERE username = LOWER(sqlc.arg('identifier')::text)
   OR email = LOWER(sqlc.arg('identifier')::text);

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = $2,
    updated_at = NOW()
WHERE id = $1;
