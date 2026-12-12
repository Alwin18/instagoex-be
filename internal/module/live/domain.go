package live

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type RoomBroadcaster interface {
	PublishRoom(ctx context.Context, room, event string, payload any)
}

type StartLiveRequest struct {
	Title string `json:"title" validate:"max=120"`
}

type CreateLiveCommentRequest struct {
	Content string `json:"content" validate:"required,min=1,max=255"`
}

type PinLiveCommentRequest struct {
	IsPinned *bool `json:"is_pinned" validate:"required"`
}

type StartLiveResponse struct {
	LiveID        uuid.UUID `json:"live_id"`
	WhipIngestURL string    `json:"whip_ingest_url"`
	StreamToken   string    `json:"stream_token"`
	PlaybackURL   string    `json:"playback_url"`
}

type HostSummary struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	FullName  string    `json:"full_name"`
	AvatarURL *string   `json:"avatar_url"`
}

type LiveCommentResponse struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	AvatarURL *string   `json:"avatar_url"`
	Content   string    `json:"content"`
	IsPinned  bool      `json:"is_pinned"`
	CreatedAt time.Time `json:"created_at"`
}

type LiveDetailResponse struct {
	ID             uuid.UUID             `json:"id"`
	Host           HostSummary           `json:"host"`
	Title          string                `json:"title"`
	PlaybackURL    string                `json:"playback_url"`
	Status         string                `json:"status"`
	ViewerCount    int32                 `json:"viewer_count"`
	PinnedComment  *LiveCommentResponse  `json:"pinned_comment,omitempty"`
	RecentComments []LiveCommentResponse `json:"recent_comments"`
	StartedAt      time.Time             `json:"started_at"`
}
