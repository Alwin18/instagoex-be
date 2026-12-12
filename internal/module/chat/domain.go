package chat

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type EventBroadcaster interface {
	PublishUsers(ctx context.Context, userIDs []uuid.UUID, event string, payload any)
	PublishRoom(ctx context.Context, room, event string, payload any)
}

type UpsertNoteRequest struct {
	Content    string `json:"content" validate:"required,min=1,max=60"`
	MusicTitle string `json:"music_title" validate:"max=120"`
}

type OpenDirectRequest struct {
	RecipientID uuid.UUID `json:"recipient_id" validate:"required"`
}

type SendMessageRequest struct {
	MsgType      string     `json:"msg_type" validate:"required,oneof=text photo voice post_share reel_share"`
	Body         string     `json:"body" validate:"max=2000"`
	MediaID      *uuid.UUID `json:"media_id"`
	SharedPostID *uuid.UUID `json:"shared_post_id"`
	SharedReelID *uuid.UUID `json:"shared_reel_id"`
	ReplyToID    *uuid.UUID `json:"reply_to_id"`
}

type ReactionRequest struct {
	Emoji string `json:"emoji" validate:"required,min=1,max=16"`
}

type BatchShareRequest struct {
	TargetType   string      `json:"target_type" validate:"required,oneof=post reel"`
	TargetID     uuid.UUID   `json:"target_id" validate:"required"`
	RecipientIDs []uuid.UUID `json:"recipient_ids" validate:"required,min=1,max=20"`
	Note         string      `json:"note" validate:"max=500"`
}

type NoteResponse struct {
	UserID     uuid.UUID `json:"user_id"`
	Username   string    `json:"username"`
	AvatarURL  *string   `json:"avatar_url"`
	Content    string    `json:"content"`
	MusicTitle string    `json:"music_title"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type ConversationPeer struct {
	ID             uuid.UUID `json:"id"`
	Username       string    `json:"username"`
	FullName       string    `json:"full_name"`
	AvatarURL      *string   `json:"avatar_url"`
	IsOnline       bool      `json:"is_online"`
	HasActiveStory bool      `json:"has_active_story"`
}

type ConversationResponse struct {
	ID                 uuid.UUID        `json:"id"`
	Peer               ConversationPeer `json:"peer"`
	LastMessagePreview string           `json:"last_message_preview"`
	LastMessageAt      time.Time        `json:"last_message_at"`
	UnreadCount        int32            `json:"unread_count"`
	Bucket             string           `json:"bucket"`
}

type ReactionSummary struct {
	Emoji       string `json:"emoji"`
	Count       int64  `json:"count"`
	UserReacted bool   `json:"user_reacted"`
}

type MessageResponse struct {
	ID           uuid.UUID         `json:"id"`
	SenderID     uuid.UUID         `json:"sender_id"`
	MsgType      string            `json:"msg_type"`
	Body         string            `json:"body"`
	MediaURL     *string           `json:"media_url,omitempty"`
	SharedPostID *uuid.UUID        `json:"shared_post_id,omitempty"`
	SharedReelID *uuid.UUID        `json:"shared_reel_id,omitempty"`
	StoryID      *uuid.UUID        `json:"story_id,omitempty"`
	ReplyToID    *uuid.UUID        `json:"reply_to_id,omitempty"`
	ReplyBody    string            `json:"reply_body,omitempty"`
	Reactions    []ReactionSummary `json:"reactions"`
	CreatedAt    time.Time         `json:"created_at"`
}
