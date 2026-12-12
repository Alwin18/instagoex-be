package notification

import (
	"context"
	"errors"
	"fmt"

	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"
	"insta-go/internal/shared/pagination"
	"insta-go/internal/shared/response"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type URLResolver interface {
	PublicURL(objectKey string) string
}

type Service struct {
	q        sqlc.Querier
	txRunner db.TxRunner
	urls     URLResolver
}

func NewService(q sqlc.Querier, txRunner db.TxRunner, urls URLResolver) *Service {
	return &Service{q: q, txRunner: txRunner, urls: urls}
}

func (s *Service) resolvePtr(key string) *string {
	if key == "" {
		return nil
	}
	u := s.urls.PublicURL(key)
	return &u
}

func (s *Service) ListNotifications(ctx context.Context, recipientID uuid.UUID, cursor string, limit int) ([]NotificationResponse, *response.CursorMeta, error) {
	cursorTime, cursorID, err := pagination.Decode(cursor)
	if err != nil {
		return nil, nil, err
	}

	rows, err := s.q.GetNotificationsFeed(ctx, sqlc.GetNotificationsFeedParams{
		RecipientID: recipientID,
		Limit:       int32(limit + 1),
		CursorTime:  db.ToPGTimestamptz(cursorTime),
		CursorID:    db.ToPGUUID(cursorID),
	})
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("list notifications: %w", err))
	}

	unread, err := s.q.CountUnreadNotifications(ctx, recipientID)
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("count unread notifications: %w", err))
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	items := make([]NotificationResponse, 0, len(rows))
	var nextCursor string
	for _, r := range rows {
		items = append(items, NotificationResponse{
			ID:        r.ID,
			NotifType: string(r.NotifType),
			Actor: ActorSummary{
				ID:          r.ActorID,
				Username:    r.ActorUsername,
				AvatarURL:   s.resolvePtr(r.ActorAvatarKey),
				IsFollowing: r.IsFollowingActor,
			},
			PostID:             db.FromPGUUID(r.PostID),
			ReelID:             db.FromPGUUID(r.ReelID),
			CommentID:          db.FromPGUUID(r.CommentID),
			StoryID:            db.FromPGUUID(r.StoryID),
			TargetThumbnailURL: s.resolvePtr(r.TargetThumbnailKey),
			Snippet:            r.Snippet,
			IsRead:             r.IsRead,
			CreatedAt:          r.CreatedAt,
		})
		nextCursor = pagination.Encode(r.CreatedAt, r.ID)
	}

	meta := &response.CursorMeta{
		HasMore:     hasMore,
		Limit:       limit,
		UnreadCount: &unread,
	}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return items, meta, nil
}

func (s *Service) MarkRead(ctx context.Context, recipientID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		if err := s.q.MarkAllNotificationsRead(ctx, recipientID); err != nil {
			return apperr.Internal(fmt.Errorf("mark all notifications read: %w", err))
		}
		return nil
	}
	if err := s.q.MarkNotificationsReadByIDs(ctx, sqlc.MarkNotificationsReadByIDsParams{
		RecipientID: recipientID,
		Column2:     ids,
	}); err != nil {
		return apperr.Internal(fmt.Errorf("mark notifications read by ids: %w", err))
	}
	return nil
}

func (s *Service) ListFollowRequests(ctx context.Context, targetID uuid.UUID, cursor string, limit int) ([]FollowRequestResponse, *response.CursorMeta, error) {
	cursorTime, cursorID, err := pagination.Decode(cursor)
	if err != nil {
		return nil, nil, err
	}

	rows, err := s.q.GetFollowRequestsFeed(ctx, sqlc.GetFollowRequestsFeedParams{
		TargetID:   targetID,
		Limit:      int32(limit + 1),
		CursorTime: db.ToPGTimestamptz(cursorTime),
		CursorID:   db.ToPGUUID(cursorID),
	})
	if err != nil {
		return nil, nil, apperr.Internal(fmt.Errorf("list follow requests: %w", err))
	}

	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}

	items := make([]FollowRequestResponse, 0, len(rows))
	var nextCursor string
	for _, r := range rows {
		items = append(items, FollowRequestResponse{
			RequestID: r.RequestID,
			Requester: RequesterSummary{
				ID:        r.RequesterID,
				Username:  r.Username,
				FullName:  r.FullName,
				AvatarURL: s.resolvePtr(r.AvatarKey),
			},
			CreatedAt: r.CreatedAt,
		})
		nextCursor = pagination.Encode(r.CreatedAt, r.RequestID)
	}

	meta := &response.CursorMeta{HasMore: hasMore, Limit: limit}
	if hasMore {
		meta.NextCursor = nextCursor
	}
	return items, meta, nil
}

func (s *Service) AcceptFollowRequest(ctx context.Context, targetID, requestID uuid.UUID) error {
	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		requesterID, err := q.DeleteFollowRequestByIDAndTarget(txCtx, sqlc.DeleteFollowRequestByIDAndTargetParams{
			ID:       requestID,
			TargetID: targetID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound("Permintaan mengikuti tidak ditemukan")
			}
			return apperr.Internal(fmt.Errorf("delete follow request: %w", err))
		}

		if err := q.LockUsersOrdered(txCtx, db.OrderedUUIDPair(requesterID, targetID)); err != nil {
			return apperr.Internal(fmt.Errorf("lock users: %w", err))
		}

		inserted, err := q.CreateUserFollow(txCtx, sqlc.CreateUserFollowParams{
			FollowerID:  requesterID,
			FollowingID: targetID,
		})
		if err != nil {
			return apperr.Internal(fmt.Errorf("create user follow: %w", err))
		}
		if inserted > 0 {
			if err := q.AdjustUserCounters(txCtx, sqlc.AdjustUserCountersParams{ID: targetID, FollowersDelta: 1}); err != nil {
				return apperr.Internal(err)
			}
			if err := q.AdjustUserCounters(txCtx, sqlc.AdjustUserCountersParams{ID: requesterID, FollowingDelta: 1}); err != nil {
				return apperr.Internal(err)
			}
		}

		_ = q.DeleteToggleNotification(txCtx, sqlc.DeleteToggleNotificationParams{
			RecipientID: targetID,
			ActorID:     requesterID,
			NotifType:   sqlc.NotificationTypeFollowRequest,
		})
		_ = q.UpsertToggleNotification(txCtx, sqlc.UpsertToggleNotificationParams{
			RecipientID: targetID,
			ActorID:     requesterID,
			NotifType:   sqlc.NotificationTypeFollow,
		})
		return nil
	})
}

func (s *Service) RejectFollowRequest(ctx context.Context, targetID, requestID uuid.UUID) error {
	return s.txRunner.RunInTx(ctx, func(txCtx context.Context) error {
		q := db.HelperTx(txCtx, s.q)
		requesterID, err := q.DeleteFollowRequestByIDAndTarget(txCtx, sqlc.DeleteFollowRequestByIDAndTargetParams{
			ID:       requestID,
			TargetID: targetID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.NotFound("Permintaan mengikuti tidak ditemukan")
			}
			return apperr.Internal(fmt.Errorf("delete follow request: %w", err))
		}

		_ = q.DeleteToggleNotification(txCtx, sqlc.DeleteToggleNotificationParams{
			RecipientID: targetID,
			ActorID:     requesterID,
			NotifType:   sqlc.NotificationTypeFollowRequest,
		})
		return nil
	})
}
