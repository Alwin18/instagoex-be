package story

import (
	"time"

	"github.com/google/uuid"
)

type CreatePollInput struct {
	Question string   `json:"question" validate:"required,min=1,max=160"`
	Options  []string `json:"options" validate:"required,min=2,max=4,dive,required,min=1,max=60"`
}

type CreateStoryRequest struct {
	MediaID    uuid.UUID        `json:"media_id" validate:"required"`
	MusicTitle string           `json:"music_title" validate:"max=160"`
	Audience   string           `json:"audience" validate:"omitempty,oneof=all close_friends"`
	Poll       *CreatePollInput `json:"poll" validate:"omitempty"`
}

type VotePollRequest struct {
	OptionID string `json:"option_id" validate:"required,max=32"`
}

type ReplyStoryRequest struct {
	Content string `json:"content" validate:"required,min=1,max=1000"`
}

type CreateHighlightRequest struct {
	Title        string      `json:"title" validate:"required,min=1,max=40"`
	CoverMediaID *uuid.UUID  `json:"cover_media_id"`
	StoryIDs     []uuid.UUID `json:"story_ids" validate:"required,min=1,max=50"`
}

type StoryFeedUser struct {
	UserID        uuid.UUID `json:"user_id"`
	Username      string    `json:"username"`
	AvatarURL     *string   `json:"avatar_url"`
	HasUnseen     bool      `json:"has_unseen"`
	IsCloseFriend bool      `json:"is_close_friend"`
	LatestAt      time.Time `json:"latest_at"`
}

type PollOptionResponse struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	VotesCount int64  `json:"votes_count"`
}

type StoryPollResponse struct {
	ID                uuid.UUID            `json:"id"`
	Question          string               `json:"question"`
	Options           []PollOptionResponse `json:"options"`
	UserVotedOptionID *string              `json:"user_voted_option_id,omitempty"`
}

type StorySegmentResponse struct {
	ID         uuid.UUID          `json:"id"`
	MediaURL   string             `json:"media_url"`
	MediaType  string             `json:"media_type"`
	MusicTitle string             `json:"music_title"`
	CreatedAt  time.Time          `json:"created_at"`
	ExpiresAt  time.Time          `json:"expires_at"`
	IsLiked    bool               `json:"is_liked"`
	Poll       *StoryPollResponse `json:"poll,omitempty"`
}

type HighlightSummary struct {
	ID           uuid.UUID `json:"id"`
	Title        string    `json:"title"`
	CoverURL     *string   `json:"cover_url"`
	StoriesCount int64     `json:"stories_count"`
}
