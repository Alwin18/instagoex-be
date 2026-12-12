-- ============================================================
-- QUERIES LINTAS TABEL (MULTI-TABLE JOINS / CTES)
-- ============================================================

-- name: GetUserProfileOwn :one
SELECT
    u.id, u.username, u.full_name, u.email, u.bio, u.website,
    COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key,
    u.is_private, u.is_verified, u.posts_count, u.followers_count, u.following_count,
    EXISTS (
        SELECT 1 FROM stories s
        WHERE s.author_id = u.id AND s.archived = FALSE AND s.expires_at > NOW()
    ) AS has_active_story
FROM users u
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE u.id = $1;

-- name: GetUserProfileOther :one
SELECT
    u.id, u.username, u.full_name, u.bio, u.website,
    COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key,
    u.is_private, u.is_verified, u.posts_count, u.followers_count, u.following_count,
    EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = $1 AND uf.following_id = u.id) AS is_following,
    EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = u.id AND uf.following_id = $1) AS is_followed_by,
    EXISTS (SELECT 1 FROM follow_requests fr WHERE fr.requester_id = $1 AND fr.target_id = u.id) AS follow_request_pending,
    EXISTS (
        SELECT 1 FROM user_blocks ub
        WHERE (ub.blocker_id = $1 AND ub.blocked_id = u.id)
           OR (ub.blocker_id = u.id AND ub.blocked_id = $1)
    ) AS is_blocked,
    EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = $1 AND cf.friend_id = u.id) AS is_close_friend,
    EXISTS (
        SELECT 1 FROM stories s
        WHERE s.author_id = u.id AND s.archived = FALSE AND s.expires_at > NOW()
          AND (s.audience = 'all' OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = u.id AND cf.friend_id = $1))
    ) AS has_active_story,
    EXISTS (
        SELECT 1 FROM stories s
        WHERE s.author_id = u.id AND s.archived = FALSE AND s.expires_at > NOW()
          AND (s.audience = 'all' OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = u.id AND cf.friend_id = $1))
          AND NOT EXISTS (SELECT 1 FROM story_views sv WHERE sv.story_id = s.id AND sv.viewer_id = $1)
    ) AS has_unseen_story
FROM users u
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE u.username = LOWER($2);

-- name: ListCloseFriends :many
SELECT
    u.id, u.username, u.full_name,
    COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key
FROM close_friends cf
JOIN users u ON u.id = cf.friend_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE cf.user_id = $1
ORDER BY u.username ASC;

-- name: ListBlockedUsers :many
SELECT
    u.id, u.username, u.full_name,
    COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key,
    ub.created_at AS blocked_at
FROM user_blocks ub
JOIN users u ON u.id = ub.blocked_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE ub.blocker_id = $1
ORDER BY ub.created_at DESC;

-- name: GetUserGridPosts :many
SELECT
    p.id, p.likes_count, p.comments_count, p.created_at,
    COALESCE(thumb.media_key, '') AS thumbnail_key,
    COALESCE(thumb.media_count, 0)::bigint AS media_count
FROM posts p
LEFT JOIN LATERAL (
    SELECT
        COALESCE(ma.processed_key, ma.raw_key) AS media_key,
        (SELECT COUNT(*) FROM post_media pm2 WHERE pm2.post_id = p.id) AS media_count
    FROM post_media pm
    JOIN media_assets ma ON ma.id = pm.media_id
    WHERE pm.post_id = p.id
    ORDER BY pm.sort_order ASC
    LIMIT 1
) thumb ON TRUE
WHERE p.author_id = sqlc.arg('target_id')::uuid
  AND p.deleted_at IS NULL
  AND p.status = sqlc.arg('post_status')::post_status
  AND (
      sqlc.arg('include_close_friends')::boolean = TRUE
      OR p.audience = 'all'
  )
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (p.created_at, p.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY p.created_at DESC, p.id DESC
LIMIT $1;

-- name: GetUserTaggedPosts :many
SELECT
    p.id, p.likes_count, p.comments_count, put.created_at AS sort_time,
    COALESCE(thumb.media_key, '') AS thumbnail_key,
    COALESCE(thumb.media_count, 0)::bigint AS media_count
FROM post_user_tags put
JOIN posts p ON p.id = put.post_id
LEFT JOIN LATERAL (
    SELECT
        COALESCE(ma.processed_key, ma.raw_key) AS media_key,
        (SELECT COUNT(*) FROM post_media pm2 WHERE pm2.post_id = p.id) AS media_count
    FROM post_media pm
    JOIN media_assets ma ON ma.id = pm.media_id
    WHERE pm.post_id = p.id
    ORDER BY pm.sort_order ASC
    LIMIT 1
) thumb ON TRUE
WHERE put.user_id = sqlc.arg('target_id')::uuid
  AND p.deleted_at IS NULL
  AND p.status = 'published'
  AND (
      sqlc.arg('viewer_id')::uuid = p.author_id
      OR p.audience = 'all'
      OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = p.author_id AND cf.friend_id = sqlc.arg('viewer_id')::uuid)
  )
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = p.author_id)
         OR (ub.blocker_id = p.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (put.created_at, p.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY put.created_at DESC, p.id DESC
LIMIT $1;

-- name: GetUserRepostedPosts :many
SELECT
    p.id, p.likes_count, p.comments_count, pr.created_at AS sort_time,
    COALESCE(thumb.media_key, '') AS thumbnail_key,
    COALESCE(thumb.media_count, 0)::bigint AS media_count
FROM post_reposts pr
JOIN posts p ON p.id = pr.post_id
LEFT JOIN LATERAL (
    SELECT
        COALESCE(ma.processed_key, ma.raw_key) AS media_key,
        (SELECT COUNT(*) FROM post_media pm2 WHERE pm2.post_id = p.id) AS media_count
    FROM post_media pm
    JOIN media_assets ma ON ma.id = pm.media_id
    WHERE pm.post_id = p.id
    ORDER BY pm.sort_order ASC
    LIMIT 1
) thumb ON TRUE
WHERE pr.user_id = sqlc.arg('target_id')::uuid
  AND p.deleted_at IS NULL
  AND p.status = 'published'
  AND (
      sqlc.arg('viewer_id')::uuid = p.author_id
      OR p.audience = 'all'
      OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = p.author_id AND cf.friend_id = sqlc.arg('viewer_id')::uuid)
  )
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = p.author_id)
         OR (ub.blocker_id = p.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (pr.created_at, p.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY pr.created_at DESC, p.id DESC
LIMIT $1;

-- name: GetUserSavedPosts :many
SELECT
    p.id, p.likes_count, p.comments_count, ps.created_at AS sort_time,
    COALESCE(thumb.media_key, '') AS thumbnail_key,
    COALESCE(thumb.media_count, 0)::bigint AS media_count
FROM post_saves ps
JOIN posts p ON p.id = ps.post_id
LEFT JOIN LATERAL (
    SELECT
        COALESCE(ma.processed_key, ma.raw_key) AS media_key,
        (SELECT COUNT(*) FROM post_media pm2 WHERE pm2.post_id = p.id) AS media_count
    FROM post_media pm
    JOIN media_assets ma ON ma.id = pm.media_id
    WHERE pm.post_id = p.id
    ORDER BY pm.sort_order ASC
    LIMIT 1
) thumb ON TRUE
WHERE ps.user_id = sqlc.arg('viewer_id')::uuid
  AND p.deleted_at IS NULL
  AND p.status = 'published'
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (ps.created_at, p.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY ps.created_at DESC, p.id DESC
LIMIT $1;

-- name: GetHomeFeedPosts :many
WITH followed_authors AS (
    SELECT $1::uuid AS author_id
    UNION ALL
    SELECT following_id AS author_id FROM user_follows WHERE follower_id = $1
)
SELECT
    p.id, p.author_id, p.caption, p.hashtags, p.category, p.location, p.music_title,
    p.filter_id, p.filter_intensity, p.hide_like_count,
    p.likes_count, p.comments_count, p.shares_count, p.reposts_count, p.created_at,
    u.username, u.full_name,
    COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key,
    EXISTS (SELECT 1 FROM post_likes pl WHERE pl.post_id = p.id AND pl.user_id = $1) AS is_liked,
    EXISTS (SELECT 1 FROM post_saves ps WHERE ps.post_id = p.id AND ps.user_id = $1) AS is_saved,
    EXISTS (SELECT 1 FROM post_reposts pr WHERE pr.post_id = p.id AND pr.user_id = $1) AS is_reposted,
    EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = p.author_id AND cf.friend_id = $1) AS is_close_friend,
    EXISTS (
        SELECT 1 FROM stories s
        WHERE s.author_id = p.author_id AND s.archived = FALSE AND s.expires_at > NOW()
          AND (s.audience = 'all' OR s.author_id = $1 OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = p.author_id AND cf.friend_id = $1))
    ) AS has_active_story,
    EXISTS (
        SELECT 1 FROM stories s
        WHERE s.author_id = p.author_id AND s.archived = FALSE AND s.expires_at > NOW()
          AND (s.audience = 'all' OR s.author_id = $1 OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = p.author_id AND cf.friend_id = $1))
          AND NOT EXISTS (SELECT 1 FROM story_views sv WHERE sv.story_id = s.id AND sv.viewer_id = $1)
    ) AS has_unseen_story
FROM followed_authors fa
JOIN posts p ON p.author_id = fa.author_id
JOIN users u ON u.id = p.author_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE p.deleted_at IS NULL
  AND p.status = 'published'
  AND (
      p.audience = 'all'
      OR p.author_id = $1
      OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = p.author_id AND cf.friend_id = $1)
  )
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = $1 AND ub.blocked_id = p.author_id)
         OR (ub.blocker_id = p.author_id AND ub.blocked_id = $1)
  )
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (p.created_at, p.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY p.created_at DESC, p.id DESC
LIMIT $2;

-- name: GetPostDetail :one
SELECT
    p.id, p.author_id, p.caption, p.hashtags, p.category, p.location, p.music_title,
    p.filter_id, p.filter_intensity, p.audience, p.hide_like_count, p.status,
    p.likes_count, p.comments_count, p.shares_count, p.reposts_count, p.created_at,
    u.username, u.full_name, u.is_private,
    COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key,
    EXISTS (SELECT 1 FROM post_likes pl WHERE pl.post_id = p.id AND pl.user_id = $1) AS is_liked,
    EXISTS (SELECT 1 FROM post_saves ps WHERE ps.post_id = p.id AND ps.user_id = $1) AS is_saved,
    EXISTS (SELECT 1 FROM post_reposts pr WHERE pr.post_id = p.id AND pr.user_id = $1) AS is_reposted,
    EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = $1 AND uf.following_id = p.author_id) AS is_following_author,
    EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = p.author_id AND cf.friend_id = $1) AS is_close_friend,
    EXISTS (
        SELECT 1 FROM user_blocks ub
        WHERE (ub.blocker_id = $1 AND ub.blocked_id = p.author_id)
           OR (ub.blocker_id = p.author_id AND ub.blocked_id = $1)
    ) AS is_blocked
FROM posts p
JOIN users u ON u.id = p.author_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE p.id = $2 AND p.deleted_at IS NULL;

-- name: GetPostMediaBatch :many
SELECT
    pm.post_id, pm.media_id, pm.alt_text, pm.sort_order,
    COALESCE(ma.processed_key, ma.raw_key) AS media_key,
    ma.width, ma.height
FROM post_media pm
JOIN media_assets ma ON ma.id = pm.media_id
WHERE pm.post_id = ANY($1::uuid[])
ORDER BY pm.post_id, pm.sort_order ASC;

-- name: GetTopCommentsBatch :many
SELECT DISTINCT ON (c.post_id)
    c.post_id, u.username, c.content
FROM comments c
JOIN users u ON u.id = c.author_id
WHERE c.post_id = ANY($1::uuid[])
  AND c.parent_id IS NULL
  AND c.deleted_at IS NULL
ORDER BY c.post_id, c.is_pinned DESC, c.likes_count DESC, c.created_at DESC;

-- name: GetPostCommentsNewest :many
SELECT
    c.id, c.author_id, c.content, c.gif_url, c.is_pinned, c.likes_count, c.created_at,
    u.username, COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key,
    EXISTS (SELECT 1 FROM comment_likes cl WHERE cl.comment_id = c.id AND cl.user_id = $1) AS is_liked
FROM comments c
JOIN users u ON u.id = c.author_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE c.post_id = $2
  AND c.parent_id IS NULL
  AND c.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = $1 AND ub.blocked_id = c.author_id)
         OR (ub.blocker_id = c.author_id AND ub.blocked_id = $1)
  )
  AND (
      sqlc.narg('cursor_pinned')::boolean IS NULL
      OR sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (c.is_pinned, c.created_at, c.id) < (sqlc.narg('cursor_pinned')::boolean, sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY c.is_pinned DESC, c.created_at DESC, c.id DESC
LIMIT $3;

-- name: GetPostCommentsTop :many
SELECT
    c.id, c.author_id, c.content, c.gif_url, c.is_pinned, c.likes_count, c.created_at,
    u.username, COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key,
    EXISTS (SELECT 1 FROM comment_likes cl WHERE cl.comment_id = c.id AND cl.user_id = $1) AS is_liked
FROM comments c
JOIN users u ON u.id = c.author_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE c.post_id = $2
  AND c.parent_id IS NULL
  AND c.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = $1 AND ub.blocked_id = c.author_id)
         OR (ub.blocker_id = c.author_id AND ub.blocked_id = $1)
  )
  AND (
      sqlc.narg('cursor_pinned')::boolean IS NULL
      OR sqlc.narg('cursor_likes')::int IS NULL
      OR sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (c.is_pinned, c.likes_count, c.created_at, c.id) < (sqlc.narg('cursor_pinned')::boolean, sqlc.narg('cursor_likes')::int, sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY c.is_pinned DESC, c.likes_count DESC, c.created_at DESC, c.id DESC
LIMIT $3;

-- name: GetCommentRepliesBatch :many
SELECT
    c.id, c.parent_id, c.author_id, c.content, c.gif_url, c.likes_count, c.created_at,
    u.username, COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key,
    EXISTS (SELECT 1 FROM comment_likes cl WHERE cl.comment_id = c.id AND cl.user_id = $1) AS is_liked
FROM comments c
JOIN users u ON u.id = c.author_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE c.parent_id = ANY($2::uuid[])
  AND c.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = $1 AND ub.blocked_id = c.author_id)
         OR (ub.blocker_id = c.author_id AND ub.blocked_id = $1)
  )
ORDER BY c.created_at ASC, c.id ASC;

-- name: GetNotificationsFeed :many
SELECT
    n.id, n.notif_type, n.post_id, n.reel_id, n.comment_id, n.story_id, n.is_read, n.created_at,
    a.id AS actor_id, a.username AS actor_username,
    COALESCE(ama.processed_key, ama.raw_key, '') AS actor_avatar_key,
    EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = sqlc.arg('recipient_id')::uuid AND uf.following_id = a.id) AS is_following_actor,
    COALESCE(LEFT(c.content, 80), '')::text AS snippet,
    COALESCE(pthumb.media_key, '') AS target_thumbnail_key
FROM notifications n
JOIN users a ON a.id = n.actor_id
LEFT JOIN media_assets ama ON ama.id = a.avatar_media_id
LEFT JOIN comments c ON c.id = n.comment_id AND c.deleted_at IS NULL
LEFT JOIN LATERAL (
    SELECT COALESCE(ma.processed_key, ma.raw_key) AS media_key
    FROM post_media pm
    JOIN media_assets ma ON ma.id = pm.media_id
    WHERE pm.post_id = n.post_id
    ORDER BY pm.sort_order ASC
    LIMIT 1
) pthumb ON n.post_id IS NOT NULL
WHERE n.recipient_id = sqlc.arg('recipient_id')::uuid
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (n.created_at, n.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY n.created_at DESC, n.id DESC
LIMIT $1;

-- name: GetFollowRequestsFeed :many
SELECT
    fr.id AS request_id, fr.created_at,
    u.id AS requester_id, u.username, u.full_name,
    COALESCE(ma.processed_key, ma.raw_key, '') AS avatar_key
FROM follow_requests fr
JOIN users u ON u.id = fr.requester_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE fr.target_id = $1
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (fr.created_at, fr.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY fr.created_at DESC, fr.id DESC
LIMIT $2;

-- name: GetStoriesFeed :many
SELECT
    u.id AS user_id,
    u.username,
    COALESCE(ama.processed_key, ama.raw_key, '')::text AS avatar_key,
    BOOL_OR(sv.story_id IS NULL) AS has_unseen,
    BOOL_OR(s.audience = 'close_friends') AS is_close_friend,
    MAX(s.created_at)::timestamptz AS latest_at
FROM stories s
JOIN users u ON u.id = s.author_id
LEFT JOIN media_assets ama ON ama.id = u.avatar_media_id
LEFT JOIN story_views sv ON sv.story_id = s.id AND sv.viewer_id = sqlc.arg('viewer_id')::uuid
WHERE s.archived = FALSE
  AND s.expires_at > NOW()
  AND (
      s.author_id = sqlc.arg('viewer_id')::uuid
      OR EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = sqlc.arg('viewer_id')::uuid AND uf.following_id = s.author_id)
  )
  AND (
      s.audience = 'all'
      OR s.author_id = sqlc.arg('viewer_id')::uuid
      OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = s.author_id AND cf.friend_id = sqlc.arg('viewer_id')::uuid)
  )
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = s.author_id)
         OR (ub.blocker_id = s.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
GROUP BY u.id, u.username, ama.processed_key, ama.raw_key
ORDER BY (u.id = sqlc.arg('viewer_id')::uuid) DESC, BOOL_OR(sv.story_id IS NULL) DESC, MAX(s.created_at) DESC;

-- name: GetUserActiveStories :many
SELECT
    s.id, s.author_id, s.music_title, s.audience, s.created_at, s.expires_at,
    COALESCE(ma.processed_key, ma.raw_key)::text AS media_key,
    ma.mime_type,
    COALESCE(sv.liked, FALSE)::boolean AS is_liked,
    sp.id AS poll_id,
    sp.question AS poll_question,
    sp.options AS poll_options
FROM stories s
JOIN users u ON u.id = s.author_id
JOIN media_assets ma ON ma.id = s.media_id
LEFT JOIN story_views sv ON sv.story_id = s.id AND sv.viewer_id = sqlc.arg('viewer_id')::uuid
LEFT JOIN story_polls sp ON sp.story_id = s.id
WHERE u.username = LOWER(sqlc.arg('username')::text)
  AND s.archived = FALSE
  AND s.expires_at > NOW()
  AND (
      s.audience = 'all'
      OR s.author_id = sqlc.arg('viewer_id')::uuid
      OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = s.author_id AND cf.friend_id = sqlc.arg('viewer_id')::uuid)
  )
ORDER BY s.created_at ASC;

-- name: GetUserHighlights :many
SELECT
    h.id, h.title,
    COALESCE(
        cma.processed_key, cma.raw_key,
        (
            SELECT COALESCE(sma.processed_key, sma.raw_key, '')
            FROM highlight_stories hs2
            JOIN stories s2 ON s2.id = hs2.story_id
            JOIN media_assets sma ON sma.id = s2.media_id
            WHERE hs2.highlight_id = h.id
            ORDER BY hs2.sort_order ASC
            LIMIT 1
        ),
        ''
    )::text AS cover_key,
    (SELECT COUNT(*)::bigint FROM highlight_stories hs WHERE hs.highlight_id = h.id) AS stories_count
FROM highlights h
LEFT JOIN media_assets cma ON cma.id = h.cover_media_id
WHERE h.user_id = $1
ORDER BY h.sort_order ASC, h.created_at DESC;

-- name: GetHighlightStories :many
SELECT
    s.id, s.author_id, s.music_title, s.audience, s.created_at, s.expires_at,
    COALESCE(ma.processed_key, ma.raw_key)::text AS media_key,
    ma.mime_type,
    COALESCE(sv.liked, FALSE)::boolean AS is_liked,
    sp.id AS poll_id,
    sp.question AS poll_question,
    sp.options AS poll_options
FROM highlight_stories hs
JOIN stories s ON s.id = hs.story_id
JOIN media_assets ma ON ma.id = s.media_id
LEFT JOIN story_views sv ON sv.story_id = s.id AND sv.viewer_id = sqlc.arg('viewer_id')::uuid
LEFT JOIN story_polls sp ON sp.story_id = s.id
WHERE hs.highlight_id = sqlc.arg('highlight_id')::uuid
  AND (
      s.audience = 'all'
      OR s.author_id = sqlc.arg('viewer_id')::uuid
      OR EXISTS (SELECT 1 FROM close_friends cf WHERE cf.user_id = s.author_id AND cf.friend_id = sqlc.arg('viewer_id')::uuid)
  )
ORDER BY hs.sort_order ASC, s.created_at ASC;

-- name: GetExplorePosts :many
SELECT
    p.id, p.created_at,
    COALESCE(thumb.media_key, '')::text AS thumbnail_key,
    COALESCE(thumb.media_count, 0)::bigint AS media_count
FROM posts p
JOIN users u ON u.id = p.author_id
LEFT JOIN LATERAL (
    SELECT
        COALESCE(ma.processed_key, ma.raw_key) AS media_key,
        (SELECT COUNT(*) FROM post_media pm2 WHERE pm2.post_id = p.id) AS media_count
    FROM post_media pm
    JOIN media_assets ma ON ma.id = pm.media_id
    WHERE pm.post_id = p.id
    ORDER BY pm.sort_order ASC
    LIMIT 1
) thumb ON TRUE
WHERE p.deleted_at IS NULL
  AND p.status = 'published'
  AND p.audience = 'all'
  AND (
      u.is_private = FALSE
      OR p.author_id = sqlc.arg('viewer_id')::uuid
      OR EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = sqlc.arg('viewer_id')::uuid AND uf.following_id = p.author_id)
  )
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = p.author_id)
         OR (ub.blocker_id = p.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
  AND (sqlc.narg('category')::explore_category IS NULL OR p.category = sqlc.narg('category')::explore_category)
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (p.created_at, p.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY p.created_at DESC, p.id DESC
LIMIT $1;

-- name: SearchUsers :many
SELECT
    u.id, u.username, u.full_name,
    COALESCE(ma.processed_key, ma.raw_key, '')::text AS avatar_key,
    EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = sqlc.arg('viewer_id')::uuid AND uf.following_id = u.id) AS is_following
FROM users u
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE (
    u.username ILIKE '%' || sqlc.arg('q')::text || '%'
    OR u.full_name ILIKE '%' || sqlc.arg('q')::text || '%'
)
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = u.id)
         OR (ub.blocker_id = u.id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
ORDER BY (u.username LIKE LOWER(sqlc.arg('q')::text) || '%') DESC, u.followers_count DESC, u.id ASC
LIMIT $1;

-- name: SearchPosts :many
SELECT
    p.id, p.created_at,
    COALESCE(thumb.media_key, '')::text AS thumbnail_key,
    COALESCE(thumb.media_count, 0)::bigint AS media_count
FROM posts p
JOIN users u ON u.id = p.author_id
LEFT JOIN LATERAL (
    SELECT
        COALESCE(ma.processed_key, ma.raw_key) AS media_key,
        (SELECT COUNT(*) FROM post_media pm2 WHERE pm2.post_id = p.id) AS media_count
    FROM post_media pm
    JOIN media_assets ma ON ma.id = pm.media_id
    WHERE pm.post_id = p.id
    ORDER BY pm.sort_order ASC
    LIMIT 1
) thumb ON TRUE
WHERE p.deleted_at IS NULL
  AND p.status = 'published'
  AND p.audience = 'all'
  AND (
      u.is_private = FALSE
      OR p.author_id = sqlc.arg('viewer_id')::uuid
      OR EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = sqlc.arg('viewer_id')::uuid AND uf.following_id = p.author_id)
  )
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = p.author_id)
         OR (ub.blocker_id = p.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
  AND (
      p.caption ILIKE '%' || sqlc.arg('q')::text || '%'
      OR p.location ILIKE '%' || sqlc.arg('q')::text || '%'
      OR LOWER(sqlc.arg('q')::text) = ANY(p.hashtags)
  )
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (p.created_at, p.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY p.created_at DESC, p.id DESC
LIMIT $1;

-- name: GetReelsFeedAll :many
SELECT
    r.id, r.author_id, r.caption, r.category, r.audio_title,
    r.likes_count, r.comments_count, r.shares_count, r.reposts_count, r.created_at,
    COALESCE(ma.processed_key, ma.raw_key)::text AS video_key,
    COALESCE(ma.poster_key, '')::text AS poster_key,
    u.username, u.full_name,
    COALESCE(uma.processed_key, uma.raw_key, '')::text AS avatar_key,
    EXISTS (SELECT 1 FROM reel_likes rl WHERE rl.reel_id = r.id AND rl.user_id = sqlc.arg('viewer_id')::uuid) AS is_liked,
    EXISTS (SELECT 1 FROM reel_saves rs WHERE rs.reel_id = r.id AND rs.user_id = sqlc.arg('viewer_id')::uuid) AS is_saved,
    EXISTS (SELECT 1 FROM reel_reposts rr WHERE rr.reel_id = r.id AND rr.user_id = sqlc.arg('viewer_id')::uuid) AS is_reposted,
    EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = sqlc.arg('viewer_id')::uuid AND uf.following_id = r.author_id) AS is_following_author
FROM reels r
JOIN media_assets ma ON ma.id = r.media_id
JOIN users u ON u.id = r.author_id
LEFT JOIN media_assets uma ON uma.id = u.avatar_media_id
WHERE r.deleted_at IS NULL
  AND (
      u.is_private = FALSE
      OR r.author_id = sqlc.arg('viewer_id')::uuid
      OR EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = sqlc.arg('viewer_id')::uuid AND uf.following_id = r.author_id)
  )
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = r.author_id)
         OR (ub.blocker_id = r.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (r.created_at, r.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY r.created_at DESC, r.id DESC
LIMIT $1;

-- name: GetReelsFeedFriends :many
WITH followed_authors AS (
    SELECT sqlc.arg('viewer_id')::uuid AS author_id
    UNION ALL
    SELECT following_id AS author_id FROM user_follows WHERE follower_id = sqlc.arg('viewer_id')::uuid
)
SELECT
    r.id, r.author_id, r.caption, r.category, r.audio_title,
    r.likes_count, r.comments_count, r.shares_count, r.reposts_count, r.created_at,
    COALESCE(ma.processed_key, ma.raw_key)::text AS video_key,
    COALESCE(ma.poster_key, '')::text AS poster_key,
    u.username, u.full_name,
    COALESCE(uma.processed_key, uma.raw_key, '')::text AS avatar_key,
    EXISTS (SELECT 1 FROM reel_likes rl WHERE rl.reel_id = r.id AND rl.user_id = sqlc.arg('viewer_id')::uuid) AS is_liked,
    EXISTS (SELECT 1 FROM reel_saves rs WHERE rs.reel_id = r.id AND rs.user_id = sqlc.arg('viewer_id')::uuid) AS is_saved,
    EXISTS (SELECT 1 FROM reel_reposts rr WHERE rr.reel_id = r.id AND rr.user_id = sqlc.arg('viewer_id')::uuid) AS is_reposted,
    TRUE AS is_following_author
FROM followed_authors fa
JOIN reels r ON r.author_id = fa.author_id
JOIN media_assets ma ON ma.id = r.media_id
JOIN users u ON u.id = r.author_id
LEFT JOIN media_assets uma ON uma.id = u.avatar_media_id
WHERE r.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = r.author_id)
         OR (ub.blocker_id = r.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (r.created_at, r.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY r.created_at DESC, r.id DESC
LIMIT $1;

-- name: GetReelDetail :one
SELECT
    r.id, r.author_id, r.caption, r.category, r.audio_title,
    r.likes_count, r.comments_count, r.shares_count, r.reposts_count, r.created_at,
    COALESCE(ma.processed_key, ma.raw_key)::text AS video_key,
    COALESCE(ma.poster_key, '')::text AS poster_key,
    u.username, u.full_name, u.is_private,
    COALESCE(uma.processed_key, uma.raw_key, '')::text AS avatar_key,
    EXISTS (SELECT 1 FROM reel_likes rl WHERE rl.reel_id = r.id AND rl.user_id = sqlc.arg('viewer_id')::uuid) AS is_liked,
    EXISTS (SELECT 1 FROM reel_saves rs WHERE rs.reel_id = r.id AND rs.user_id = sqlc.arg('viewer_id')::uuid) AS is_saved,
    EXISTS (SELECT 1 FROM reel_reposts rr WHERE rr.reel_id = r.id AND rr.user_id = sqlc.arg('viewer_id')::uuid) AS is_reposted,
    EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = sqlc.arg('viewer_id')::uuid AND uf.following_id = r.author_id) AS is_following_author,
    EXISTS (
        SELECT 1 FROM user_blocks ub
        WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = r.author_id)
           OR (ub.blocker_id = r.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
    ) AS is_blocked
FROM reels r
JOIN media_assets ma ON ma.id = r.media_id
JOIN users u ON u.id = r.author_id
LEFT JOIN media_assets uma ON uma.id = u.avatar_media_id
WHERE r.id = sqlc.arg('reel_id')::uuid AND r.deleted_at IS NULL;

-- name: GetReelCommentsNewest :many
SELECT
    c.id, c.author_id, c.content, c.gif_url, c.is_pinned, c.likes_count, c.created_at,
    u.username, COALESCE(ma.processed_key, ma.raw_key, '')::text AS avatar_key,
    EXISTS (SELECT 1 FROM comment_likes cl WHERE cl.comment_id = c.id AND cl.user_id = sqlc.arg('viewer_id')::uuid) AS is_liked
FROM comments c
JOIN users u ON u.id = c.author_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE c.reel_id = sqlc.arg('reel_id')::uuid
  AND c.parent_id IS NULL
  AND c.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = c.author_id)
         OR (ub.blocker_id = c.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
  AND (
      sqlc.narg('cursor_pinned')::boolean IS NULL
      OR sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (c.is_pinned, c.created_at, c.id) < (sqlc.narg('cursor_pinned')::boolean, sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY c.is_pinned DESC, c.created_at DESC, c.id DESC
LIMIT $1;

-- name: GetReelCommentsTop :many
SELECT
    c.id, c.author_id, c.content, c.gif_url, c.is_pinned, c.likes_count, c.created_at,
    u.username, COALESCE(ma.processed_key, ma.raw_key, '')::text AS avatar_key,
    EXISTS (SELECT 1 FROM comment_likes cl WHERE cl.comment_id = c.id AND cl.user_id = sqlc.arg('viewer_id')::uuid) AS is_liked
FROM comments c
JOIN users u ON u.id = c.author_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE c.reel_id = sqlc.arg('reel_id')::uuid
  AND c.parent_id IS NULL
  AND c.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = c.author_id)
         OR (ub.blocker_id = c.author_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
  AND (
      sqlc.narg('cursor_pinned')::boolean IS NULL
      OR sqlc.narg('cursor_likes')::int IS NULL
      OR sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (c.is_pinned, c.likes_count, c.created_at, c.id) < (sqlc.narg('cursor_pinned')::boolean, sqlc.narg('cursor_likes')::int, sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY c.is_pinned DESC, c.likes_count DESC, c.created_at DESC, c.id DESC
LIMIT $1;

-- name: GetFriendsNotes :many
SELECT
    n.user_id, u.username,
    COALESCE(ma.processed_key, ma.raw_key, '')::text AS avatar_key,
    n.content, n.music_title, n.expires_at
FROM notes n
JOIN users u ON u.id = n.user_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE n.expires_at > NOW()
  AND (
      n.user_id = sqlc.arg('viewer_id')::uuid
      OR EXISTS (SELECT 1 FROM user_follows uf WHERE uf.follower_id = sqlc.arg('viewer_id')::uuid AND uf.following_id = n.user_id)
  )
  AND NOT EXISTS (
      SELECT 1 FROM user_blocks ub
      WHERE (ub.blocker_id = sqlc.arg('viewer_id')::uuid AND ub.blocked_id = n.user_id)
         OR (ub.blocker_id = n.user_id AND ub.blocked_id = sqlc.arg('viewer_id')::uuid)
  )
ORDER BY (n.user_id = sqlc.arg('viewer_id')::uuid) DESC, n.updated_at DESC;

-- name: GetConversationsInbox :many
SELECT
    c.id,
    cp.bucket,
    cp.unread_count,
    cp.last_message_at,
    peer.id AS peer_id,
    peer.username AS peer_username,
    peer.full_name AS peer_full_name,
    COALESCE(pma.processed_key, pma.raw_key, '')::text AS peer_avatar_key,
    EXISTS (
        SELECT 1 FROM stories s
        WHERE s.author_id = peer.id AND s.archived = FALSE AND s.expires_at > NOW()
    ) AS peer_has_active_story,
    COALESCE(lm.msg_type::text, 'text')::text AS last_msg_type,
    COALESCE(lm.body, '')::text AS last_msg_body
FROM conversation_participants cp
JOIN conversations c ON c.id = cp.conversation_id
JOIN conversation_participants cp2 ON cp2.conversation_id = c.id AND cp2.user_id <> cp.user_id
JOIN users peer ON peer.id = cp2.user_id
LEFT JOIN media_assets pma ON pma.id = peer.avatar_media_id
LEFT JOIN messages lm ON lm.id = c.last_message_id
WHERE cp.user_id = sqlc.arg('viewer_id')::uuid
  AND cp.bucket = sqlc.arg('bucket')::conversation_bucket
  AND cp.last_message_at IS NOT NULL
  AND (
      sqlc.arg('q')::text = ''
      OR peer.username ILIKE '%' || sqlc.arg('q')::text || '%'
      OR peer.full_name ILIKE '%' || sqlc.arg('q')::text || '%'
  )
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (cp.last_message_at, cp.conversation_id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY cp.last_message_at DESC, cp.conversation_id DESC
LIMIT $1;

-- name: GetConversationMessages :many
SELECT
    m.id, m.sender_id, m.msg_type, m.body,
    m.media_id, COALESCE(ma.processed_key, ma.raw_key, '')::text AS media_key,
    m.shared_post_id, m.shared_reel_id, m.story_id, m.reply_to_id, m.created_at,
    COALESCE(rto.body, '')::text AS reply_body
FROM messages m
LEFT JOIN media_assets ma ON ma.id = m.media_id
LEFT JOIN messages rto ON rto.id = m.reply_to_id
WHERE m.conversation_id = sqlc.arg('conversation_id')::uuid
  AND (
      sqlc.narg('cursor_time')::timestamptz IS NULL
      OR sqlc.narg('cursor_id')::uuid IS NULL
      OR (m.created_at, m.id) < (sqlc.narg('cursor_time')::timestamptz, sqlc.narg('cursor_id')::uuid)
  )
ORDER BY m.created_at DESC, m.id DESC
LIMIT $1;

-- name: GetLiveStreamDetail :one
SELECT
    ls.id, ls.host_id, ls.title, ls.playback_url, ls.status, ls.viewer_count, ls.started_at, ls.ended_at,
    u.username AS host_username, u.full_name AS host_full_name,
    COALESCE(ma.processed_key, ma.raw_key, '')::text AS host_avatar_key
FROM live_streams ls
JOIN users u ON u.id = ls.host_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE ls.id = $1;

-- name: GetRecentLiveComments :many
SELECT
    lc.id, lc.live_id, lc.author_id, lc.content, lc.is_pinned, lc.created_at,
    u.username, COALESCE(ma.processed_key, ma.raw_key, '')::text AS avatar_key
FROM live_comments lc
JOIN users u ON u.id = lc.author_id
LEFT JOIN media_assets ma ON ma.id = u.avatar_media_id
WHERE lc.live_id = $1
ORDER BY lc.is_pinned DESC, lc.created_at DESC
LIMIT $2;
