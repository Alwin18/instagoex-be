package notification

import (
	"time"

	"github.com/google/uuid"
)

type MarkReadRequest struct {
	NotificationIDs []uuid.UUID `json:"notification_ids" validate:"max=200"`
}

type ActorSummary struct {
	ID          uuid.UUID `json:"id"`
	Username    string    `json:"username"`
	AvatarURL   *string   `json:"avatar_url"`
	IsFollowing bool      `json:"is_following"`
}

type NotificationResponse struct {
	ID                 uuid.UUID    `json:"id"`
	NotifType          string       `json:"notif_type"`
	Actor              ActorSummary `json:"actor"`
	PostID             *uuid.UUID   `json:"post_id,omitempty"`
	ReelID             *uuid.UUID   `json:"reel_id,omitempty"`
	CommentID          *uuid.UUID   `json:"comment_id,omitempty"`
	StoryID            *uuid.UUID   `json:"story_id,omitempty"`
	TargetThumbnailURL *string      `json:"target_thumbnail_url,omitempty"`
	Snippet            string       `json:"snippet,omitempty"`
	IsRead             bool         `json:"is_read"`
	CreatedAt          time.Time    `json:"created_at"`
}

type RequesterSummary struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	FullName  string    `json:"full_name"`
	AvatarURL *string   `json:"avatar_url"`
}

type FollowRequestResponse struct {
	RequestID uuid.UUID        `json:"request_id"`
	Requester RequesterSummary `json:"requester"`
	CreatedAt time.Time        `json:"created_at"`
}
