-- name: IncrementHashtags :exec
INSERT INTO hashtags (tag, posts_count)
SELECT LOWER(t), 1
FROM unnest($1::text[]) AS t
ON CONFLICT (tag) DO UPDATE
SET posts_count = hashtags.posts_count + 1;

-- name: DecrementHashtags :exec
UPDATE hashtags
SET posts_count = GREATEST(0, posts_count - 1)
WHERE tag = ANY($1::text[]);

-- name: SearchHashtags :many
SELECT tag, posts_count
FROM hashtags
WHERE tag ILIKE '%' || LOWER(sqlc.arg('q')::text) || '%'
ORDER BY (tag LIKE LOWER(sqlc.arg('q')::text) || '%') DESC, posts_count DESC, tag ASC
LIMIT $1;
