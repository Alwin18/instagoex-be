package worker

import (
	"context"
	"encoding/json"
	"fmt"

	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const TaskTypeNotificationFanout = "notification:fanout"

// NotificationFanoutPayload carries an async notification write request.
type NotificationFanoutPayload struct {
	RecipientID uuid.UUID             `json:"recipient_id"`
	ActorID     uuid.UUID             `json:"actor_id"`
	NotifType   sqlc.NotificationType `json:"notif_type"`
	PostID      *uuid.UUID            `json:"post_id,omitempty"`
	ReelID      *uuid.UUID            `json:"reel_id,omitempty"`
	CommentID   *uuid.UUID            `json:"comment_id,omitempty"`
	StoryID     *uuid.UUID            `json:"story_id,omitempty"`
}

// NotificationHandler persists queued notification events cleanly.
type NotificationHandler struct {
	q sqlc.Querier
}

// NewNotificationHandler constructs a NotificationHandler.
func NewNotificationHandler(q sqlc.Querier) *NotificationHandler {
	return &NotificationHandler{q: q}
}

// ProcessTask handles notification:fanout jobs.
func (h *NotificationHandler) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var p NotificationFanoutPayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("unmarshal notification fanout: %w", err)
	}
	if p.RecipientID == p.ActorID {
		return nil
	}

	switch p.NotifType {
	case sqlc.NotificationTypeLike, sqlc.NotificationTypeRepost, sqlc.NotificationTypeFollow, sqlc.NotificationTypeFollowRequest:
		return h.q.UpsertToggleNotification(ctx, sqlc.UpsertToggleNotificationParams{
			RecipientID: p.RecipientID,
			ActorID:     p.ActorID,
			NotifType:   p.NotifType,
			PostID:      db.ToPGUUID(p.PostID),
			ReelID:      db.ToPGUUID(p.ReelID),
			CommentID:   db.ToPGUUID(p.CommentID),
			StoryID:     db.ToPGUUID(p.StoryID),
		})
	default:
		return h.q.CreateEventNotification(ctx, sqlc.CreateEventNotificationParams{
			RecipientID: p.RecipientID,
			ActorID:     p.ActorID,
			NotifType:   p.NotifType,
			PostID:      db.ToPGUUID(p.PostID),
			ReelID:      db.ToPGUUID(p.ReelID),
			CommentID:   db.ToPGUUID(p.CommentID),
			StoryID:     db.ToPGUUID(p.StoryID),
		})
	}
}
