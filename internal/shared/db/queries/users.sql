-- name: CreateUser :one
INSERT INTO users (username, full_name, email, password_hash)
VALUES ($1, $2, LOWER(sqlc.arg('email')::text), $3)
RETURNING id, username, full_name, email, avatar_media_id, is_private, created_at;

-- name: GetUserByID :one
SELECT id, username, full_name, email, password_hash, bio, website, avatar_media_id, is_private, is_verified, posts_count, followers_count, following_count, created_at, updated_at
FROM users
WHERE id = $1;

-- name: GetUserByUsername :one
SELECT id, username, full_name, email, bio, website, avatar_media_id, is_private, is_verified, posts_count, followers_count, following_count, created_at, updated_at
FROM users
WHERE username = LOWER($1);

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

-- name: UpdateUserProfile :one
UPDATE users
SET full_name = COALESCE(sqlc.narg('full_name'), full_name),
    username = COALESCE(sqlc.narg('username'), username),
    bio = COALESCE(sqlc.narg('bio'), bio),
    website = COALESCE(sqlc.narg('website'), website),
    avatar_media_id = CASE
        WHEN sqlc.arg('clear_avatar')::boolean THEN NULL
        ELSE COALESCE(sqlc.narg('avatar_media_id'), avatar_media_id)
    END,
    updated_at = NOW()
WHERE id = $1
RETURNING id, username, full_name, email, bio, website, avatar_media_id, is_private, is_verified, posts_count, followers_count, following_count, updated_at;

-- name: UpdateUserPrivacy :one
UPDATE users
SET is_private = $2,
    updated_at = NOW()
WHERE id = $1
RETURNING id, is_private, updated_at;

-- name: AdjustUserCounters :exec
UPDATE users
SET posts_count = GREATEST(0, posts_count + sqlc.arg('posts_delta')::int),
    followers_count = GREATEST(0, followers_count + sqlc.arg('followers_delta')::int),
    following_count = GREATEST(0, following_count + sqlc.arg('following_delta')::int),
    updated_at = NOW()
WHERE id = $1;

-- name: LockUsersOrdered :exec
SELECT id
FROM users
WHERE id = ANY($1::uuid[])
ORDER BY id ASC
FOR UPDATE;
