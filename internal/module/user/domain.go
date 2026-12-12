package user

import (
	"time"

	"github.com/google/uuid"
)

// UpdateProfileRequest captures partial profile edits and optional avatar removal.
type UpdateProfileRequest struct {
	FullName      *string    `json:"full_name" validate:"omitempty,min=2,max=80"`
	Username      *string    `json:"username" validate:"omitempty,username"`
	Bio           *string    `json:"bio" validate:"omitempty,max=150"`
	Website       *string    `json:"website" validate:"omitempty,url,max=255"`
	AvatarMediaID *uuid.UUID `json:"avatar_media_id"`
	ClearAvatar   bool       `json:"clear_avatar"`
}

// UpdatePrivacyRequest toggles account privacy (public/private).
type UpdatePrivacyRequest struct {
	IsPrivate *bool `json:"is_private" validate:"required"`
}

// UpdateCloseFriendsRequest replaces the authenticated user's Close Friends list.
type UpdateCloseFriendsRequest struct {
	FriendIDs []uuid.UUID `json:"friend_ids" validate:"required,max=500"`
}

// OwnProfileResponse matches GET /users/me.
type OwnProfileResponse struct {
	ID             uuid.UUID `json:"id"`
	Username       string    `json:"username"`
	FullName       string    `json:"full_name"`
	Email          string    `json:"email"`
	Bio            string    `json:"bio"`
	Website        string    `json:"website"`
	AvatarURL      *string   `json:"avatar_url"`
	IsPrivate      bool      `json:"is_private"`
	IsVerified     bool      `json:"is_verified"`
	PostsCount     int32     `json:"posts_count"`
	FollowersCount int32     `json:"followers_count"`
	FollowingCount int32     `json:"following_count"`
	HasActiveStory bool      `json:"has_active_story"`
}

// OtherProfileResponse matches GET /users/:username with viewer relation flags.
type OtherProfileResponse struct {
	ID                   uuid.UUID `json:"id"`
	Username             string    `json:"username"`
	FullName             string    `json:"full_name"`
	Bio                  string    `json:"bio"`
	Website              string    `json:"website"`
	AvatarURL            *string   `json:"avatar_url"`
	IsPrivate            bool      `json:"is_private"`
	IsVerified           bool      `json:"is_verified"`
	PostsCount           int32     `json:"posts_count"`
	FollowersCount       int32     `json:"followers_count"`
	FollowingCount       int32     `json:"following_count"`
	IsFollowing          bool      `json:"is_following"`
	IsFollowedBy         bool      `json:"is_followed_by"`
	FollowRequestPending bool      `json:"follow_request_pending"`
	IsBlocked            bool      `json:"is_blocked"`
	IsCloseFriend        bool      `json:"is_close_friend"`
	CanViewPosts         bool      `json:"can_view_posts"`
	HasActiveStory       bool      `json:"has_active_story"`
	HasUnseenStory       bool      `json:"has_unseen_story"`
}

// UserListItem represents a compact user entry for Close Friends and Blocked lists.
type UserListItem struct {
	ID        uuid.UUID  `json:"id"`
	Username  string     `json:"username"`
	FullName  string     `json:"full_name"`
	AvatarURL *string    `json:"avatar_url"`
	BlockedAt *time.Time `json:"blocked_at,omitempty"`
}

// FollowActionResponse returns the resulting relationship status after follow/unfollow.
type FollowActionResponse struct {
	Status string `json:"status"`
}

// ProfilePostTile represents one grid tile in Profile tabs and Saved collection.
type ProfilePostTile struct {
	ID            uuid.UUID `json:"id"`
	TileKind      string    `json:"tile_kind"`
	ThumbnailURL  string    `json:"thumbnail_url"`
	LikesCount    int32     `json:"likes_count"`
	CommentsCount int32     `json:"comments_count"`
	CreatedAt     time.Time `json:"created_at"`
}
