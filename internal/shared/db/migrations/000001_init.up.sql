CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ============================================================
-- 0. POSTGRESQL ENUMS (TYPE-SAFE UNTUK SQLC)
-- ============================================================
CREATE TYPE media_kind AS ENUM ('avatar', 'post_image', 'story_media', 'reel_video', 'chat_media', 'voice_note');
CREATE TYPE media_status AS ENUM ('pending', 'processing', 'ready', 'failed');
CREATE TYPE content_audience AS ENUM ('all', 'close_friends');
CREATE TYPE explore_category AS ENUM ('fotografi', 'kuliner', 'arsitektur', 'kerajinan', 'wisata');
CREATE TYPE post_status AS ENUM ('published', 'draft');
CREATE TYPE post_tag_role AS ENUM ('tagged', 'collaborator');
CREATE TYPE conversation_bucket AS ENUM ('primary', 'general', 'requests');
CREATE TYPE message_type AS ENUM ('text', 'photo', 'voice', 'post_share', 'reel_share', 'story_reply');
CREATE TYPE notification_type AS ENUM ('like', 'comment', 'follow', 'follow_request', 'mention', 'repost');
CREATE TYPE live_stream_status AS ENUM ('live', 'ended');

-- ============================================================
-- A. IDENTITAS, MEDIA & SOCIAL GRAPH
-- ============================================================
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(30) NOT NULL UNIQUE,
    full_name VARCHAR(80) NOT NULL,
    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    bio VARCHAR(150) NOT NULL DEFAULT '',
    website VARCHAR(255) NOT NULL DEFAULT '',
    avatar_media_id UUID NULL,
    is_private BOOLEAN NOT NULL DEFAULT FALSE,
    is_verified BOOLEAN NOT NULL DEFAULT FALSE,
    posts_count INT NOT NULL DEFAULT 0 CHECK (posts_count >= 0),
    followers_count INT NOT NULL DEFAULT 0 CHECK (followers_count >= 0),
    following_count INT NOT NULL DEFAULT 0 CHECK (following_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_users_username_fmt CHECK (username ~ '^[a-z0-9._]{3,30}$'),
    CONSTRAINT chk_users_email_lower CHECK (email = LOWER(email))
);

CREATE TABLE media_assets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    owner_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind media_kind NOT NULL,
    mime_type VARCHAR(64) NOT NULL,
    raw_key TEXT NOT NULL,
    processed_key TEXT NULL,
    poster_key TEXT NULL,
    width INT NOT NULL DEFAULT 0,
    height INT NOT NULL DEFAULT 0,
    duration_ms INT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    status media_status NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE users
    ADD CONSTRAINT fk_users_avatar_media
    FOREIGN KEY (avatar_media_id) REFERENCES media_assets(id) ON DELETE SET NULL;

CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash CHAR(64) NOT NULL UNIQUE,
    user_agent TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_follows (
    follower_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    following_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (follower_id, following_id),
    CHECK (follower_id <> following_id)
);

CREATE TABLE follow_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    requester_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    target_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (requester_id, target_id),
    CHECK (requester_id <> target_id)
);

CREATE TABLE close_friends (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    friend_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, friend_id),
    CHECK (user_id <> friend_id)
);

CREATE TABLE user_blocks (
    blocker_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    blocked_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (blocker_id, blocked_id),
    CHECK (blocker_id <> blocked_id)
);

-- ============================================================
-- B. POSTS & REELS
-- ============================================================
CREATE TABLE posts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    caption TEXT NOT NULL DEFAULT '',
    hashtags TEXT[] NOT NULL DEFAULT '{}',
    category explore_category NULL,
    location VARCHAR(120) NOT NULL DEFAULT '',
    music_title VARCHAR(160) NOT NULL DEFAULT '',
    filter_id VARCHAR(32) NOT NULL DEFAULT 'original',
    filter_intensity SMALLINT NOT NULL DEFAULT 100 CHECK (filter_intensity BETWEEN 0 AND 100),
    audience content_audience NOT NULL DEFAULT 'all',
    hide_like_count BOOLEAN NOT NULL DEFAULT FALSE,
    status post_status NOT NULL DEFAULT 'published',
    likes_count INT NOT NULL DEFAULT 0 CHECK (likes_count >= 0),
    comments_count INT NOT NULL DEFAULT 0 CHECK (comments_count >= 0),
    shares_count INT NOT NULL DEFAULT 0 CHECK (shares_count >= 0),
    reposts_count INT NOT NULL DEFAULT 0 CHECK (reposts_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

CREATE TABLE hashtags (
    tag TEXT PRIMARY KEY,
    posts_count INT NOT NULL DEFAULT 0 CHECK (posts_count >= 0),
    CONSTRAINT chk_hashtags_tag_lower CHECK (tag = LOWER(tag))
);

CREATE TABLE post_media (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    media_id UUID NOT NULL REFERENCES media_assets(id) ON DELETE NO ACTION,
    sort_order SMALLINT NOT NULL DEFAULT 0,
    alt_text VARCHAR(255) NOT NULL DEFAULT '',
    UNIQUE (post_id, sort_order)
);

CREATE TABLE post_likes (
    post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (post_id, user_id)
);

CREATE TABLE post_saves (
    post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (post_id, user_id)
);

CREATE TABLE post_reposts (
    post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (post_id, user_id)
);

CREATE TABLE post_user_tags (
    post_id UUID NOT NULL REFERENCES posts(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role post_tag_role NOT NULL DEFAULT 'tagged',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (post_id, user_id)
);

CREATE TABLE reels (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    media_id UUID NOT NULL REFERENCES media_assets(id) ON DELETE NO ACTION,
    caption TEXT NOT NULL DEFAULT '',
    category explore_category NULL,
    audio_title VARCHAR(160) NOT NULL DEFAULT '',
    likes_count INT NOT NULL DEFAULT 0 CHECK (likes_count >= 0),
    comments_count INT NOT NULL DEFAULT 0 CHECK (comments_count >= 0),
    shares_count INT NOT NULL DEFAULT 0 CHECK (shares_count >= 0),
    reposts_count INT NOT NULL DEFAULT 0 CHECK (reposts_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL
);

CREATE TABLE reel_likes (
    reel_id UUID NOT NULL REFERENCES reels(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (reel_id, user_id)
);

CREATE TABLE reel_saves (
    reel_id UUID NOT NULL REFERENCES reels(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (reel_id, user_id)
);

CREATE TABLE reel_reposts (
    reel_id UUID NOT NULL REFERENCES reels(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (reel_id, user_id)
);

-- ============================================================
-- C. COMMENTS (TYPE-SAFE FK KE POST ATAU REEL)
-- ============================================================
CREATE TABLE comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    post_id UUID NULL REFERENCES posts(id) ON DELETE CASCADE,
    reel_id UUID NULL REFERENCES reels(id) ON DELETE CASCADE,
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    parent_id UUID NULL REFERENCES comments(id) ON DELETE CASCADE,
    content TEXT NOT NULL DEFAULT '',
    gif_url TEXT NULL,
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    likes_count INT NOT NULL DEFAULT 0 CHECK (likes_count >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ NULL,
    CHECK ((post_id IS NOT NULL)::int + (reel_id IS NOT NULL)::int = 1),
    CHECK (content <> '' OR gif_url IS NOT NULL),
    CHECK (NOT (is_pinned AND parent_id IS NOT NULL))
);

CREATE TABLE comment_likes (
    comment_id UUID NOT NULL REFERENCES comments(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (comment_id, user_id)
);

-- ============================================================
-- D. STORIES, POLLS & HIGHLIGHTS
-- ============================================================
CREATE TABLE stories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    media_id UUID NOT NULL REFERENCES media_assets(id) ON DELETE NO ACTION,
    music_title VARCHAR(160) NOT NULL DEFAULT '',
    audience content_audience NOT NULL DEFAULT 'all',
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    archived BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE story_views (
    story_id UUID NOT NULL REFERENCES stories(id) ON DELETE CASCADE,
    viewer_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    liked BOOLEAN NOT NULL DEFAULT FALSE,
    viewed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (story_id, viewer_id)
);

CREATE TABLE story_polls (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    story_id UUID NOT NULL UNIQUE REFERENCES stories(id) ON DELETE CASCADE,
    question VARCHAR(160) NOT NULL,
    options JSONB NOT NULL
);

CREATE TABLE story_poll_votes (
    poll_id UUID NOT NULL REFERENCES story_polls(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    option_id VARCHAR(32) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (poll_id, user_id)
);

CREATE TABLE highlights (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(40) NOT NULL,
    cover_media_id UUID NULL REFERENCES media_assets(id) ON DELETE SET NULL,
    sort_order SMALLINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE highlight_stories (
    highlight_id UUID NOT NULL REFERENCES highlights(id) ON DELETE CASCADE,
    story_id UUID NOT NULL REFERENCES stories(id) ON DELETE CASCADE,
    sort_order SMALLINT NOT NULL DEFAULT 0,
    PRIMARY KEY (highlight_id, story_id)
);

-- ============================================================
-- E. NOTES, MESSAGING, NOTIFICATIONS & LIVE STREAMING
-- ============================================================
CREATE TABLE notes (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    content VARCHAR(60) NOT NULL,
    music_title VARCHAR(120) NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (NOW() + INTERVAL '24 hours'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    direct_pair_key TEXT NULL UNIQUE,
    last_message_id UUID NULL,
    last_message_at TIMESTAMPTZ NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE conversation_participants (
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    bucket conversation_bucket NOT NULL DEFAULT 'primary',
    last_message_at TIMESTAMPTZ NULL,
    last_read_at TIMESTAMPTZ NULL,
    unread_count INT NOT NULL DEFAULT 0 CHECK (unread_count >= 0),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (conversation_id, user_id)
);

CREATE TABLE messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
    sender_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    msg_type message_type NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    media_id UUID NULL REFERENCES media_assets(id) ON DELETE SET NULL,
    shared_post_id UUID NULL REFERENCES posts(id) ON DELETE SET NULL,
    shared_reel_id UUID NULL REFERENCES reels(id) ON DELETE SET NULL,
    story_id UUID NULL REFERENCES stories(id) ON DELETE SET NULL,
    reply_to_id UUID NULL REFERENCES messages(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

ALTER TABLE conversations
    ADD CONSTRAINT fk_conversations_last_message
    FOREIGN KEY (last_message_id) REFERENCES messages(id) ON DELETE SET NULL;

CREATE TABLE message_reactions (
    message_id UUID NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    emoji VARCHAR(16) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (message_id, user_id)
);

CREATE TABLE notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    recipient_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    actor_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    notif_type notification_type NOT NULL,
    post_id UUID NULL REFERENCES posts(id) ON DELETE CASCADE,
    reel_id UUID NULL REFERENCES reels(id) ON DELETE CASCADE,
    comment_id UUID NULL REFERENCES comments(id) ON DELETE CASCADE,
    story_id UUID NULL REFERENCES stories(id) ON DELETE CASCADE,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE live_streams (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    host_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title VARCHAR(120) NOT NULL DEFAULT '',
    playback_url TEXT NOT NULL DEFAULT '',
    status live_stream_status NOT NULL DEFAULT 'live',
    viewer_count INT NOT NULL DEFAULT 0 CHECK (viewer_count >= 0),
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at TIMESTAMPTZ NULL
);

CREATE TABLE live_comments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    live_id UUID NOT NULL REFERENCES live_streams(id) ON DELETE CASCADE,
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    content VARCHAR(255) NOT NULL,
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ============================================================
-- F. INDEXES (CURSOR PAGINATION, LOOKUP & SEARCH)
-- ============================================================
CREATE INDEX idx_refresh_tokens_user ON refresh_tokens (user_id);
CREATE INDEX idx_refresh_tokens_expires ON refresh_tokens (expires_at) WHERE revoked_at IS NULL;
CREATE INDEX idx_refresh_tokens_revoked ON refresh_tokens (revoked_at) WHERE revoked_at IS NOT NULL;

CREATE INDEX idx_user_follows_following ON user_follows (following_id, created_at DESC);
CREATE INDEX idx_follow_requests_target ON follow_requests (target_id, created_at DESC);
CREATE INDEX idx_user_blocks_blocked ON user_blocks (blocked_id, blocker_id);
CREATE INDEX idx_media_assets_pending ON media_assets (status, created_at) WHERE status = 'pending';

CREATE INDEX idx_posts_feed_cursor ON posts (created_at DESC, id DESC) WHERE deleted_at IS NULL AND status = 'published';
CREATE INDEX idx_posts_author_cursor ON posts (author_id, created_at DESC, id DESC) WHERE deleted_at IS NULL AND status = 'published';
CREATE INDEX idx_posts_explore_category ON posts (category, created_at DESC, id DESC) WHERE category IS NOT NULL AND deleted_at IS NULL AND status = 'published';
CREATE INDEX idx_posts_hashtags_gin ON posts USING GIN (hashtags) WHERE deleted_at IS NULL AND status = 'published';
CREATE INDEX idx_hashtags_tag_trgm ON hashtags USING GIN (tag gin_trgm_ops);
CREATE INDEX idx_post_media_media ON post_media (media_id);
CREATE INDEX idx_post_saves_user ON post_saves (user_id, created_at DESC);
CREATE INDEX idx_post_reposts_user ON post_reposts (user_id, created_at DESC);
CREATE INDEX idx_post_user_tags_user ON post_user_tags (user_id, created_at DESC);

CREATE INDEX idx_reels_cursor ON reels (created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_reels_author_cursor ON reels (author_id, created_at DESC, id DESC) WHERE deleted_at IS NULL;
CREATE INDEX idx_reels_explore_category ON reels (category, created_at DESC, id DESC) WHERE category IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_reels_media ON reels (media_id);
CREATE INDEX idx_reel_saves_user ON reel_saves (user_id, created_at DESC);
CREATE INDEX idx_reel_reposts_user ON reel_reposts (user_id, created_at DESC);

CREATE INDEX idx_comments_post_cursor ON comments (post_id, is_pinned DESC, created_at DESC, id DESC) WHERE post_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_comments_reel_cursor ON comments (reel_id, is_pinned DESC, created_at DESC, id DESC) WHERE reel_id IS NOT NULL AND deleted_at IS NULL;
CREATE INDEX idx_comments_parent ON comments (parent_id, created_at ASC, id ASC) WHERE parent_id IS NOT NULL AND deleted_at IS NULL;
CREATE UNIQUE INDEX uq_comments_pinned_post ON comments (post_id) WHERE is_pinned = TRUE AND deleted_at IS NULL AND post_id IS NOT NULL;
CREATE UNIQUE INDEX uq_comments_pinned_reel ON comments (reel_id) WHERE is_pinned = TRUE AND deleted_at IS NULL AND reel_id IS NOT NULL;

CREATE INDEX idx_stories_active ON stories (author_id, expires_at DESC) WHERE archived = FALSE;
CREATE INDEX idx_stories_media ON stories (media_id);
CREATE INDEX idx_notes_expires ON notes (expires_at);
CREATE INDEX idx_conv_participant_inbox ON conversation_participants (user_id, bucket, last_message_at DESC, conversation_id DESC) WHERE last_message_at IS NOT NULL;
CREATE INDEX idx_messages_conv_cursor ON messages (conversation_id, created_at DESC, id DESC);
CREATE INDEX idx_notifications_recipient ON notifications (recipient_id, created_at DESC, id DESC);
CREATE INDEX idx_notifications_unread ON notifications (recipient_id) WHERE is_read = FALSE;
CREATE UNIQUE INDEX uq_notifications_toggle ON notifications (recipient_id, actor_id, notif_type, post_id, reel_id, comment_id, story_id) NULLS NOT DISTINCT WHERE notif_type IN ('like', 'repost', 'follow', 'follow_request');
CREATE UNIQUE INDEX uq_live_streams_active_host ON live_streams (host_id) WHERE status = 'live';
CREATE INDEX idx_live_comments_live ON live_comments (live_id, created_at DESC);
CREATE UNIQUE INDEX uq_live_comments_pinned ON live_comments (live_id) WHERE is_pinned = TRUE;

CREATE INDEX idx_users_username_trgm ON users USING GIN (username gin_trgm_ops);
CREATE INDEX idx_users_fullname_trgm ON users USING GIN (full_name gin_trgm_ops);
