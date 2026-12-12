package notification

import (
	"context"
	"testing"

	"insta-go/internal/shared/db/sqlc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type stubTx struct{}

func (s *stubTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubURLs struct{}

func (s *stubURLs) PublicURL(k string) string { return "https://cdn.insta-go.id/" + k }

type stubNotifQuerier struct {
	sqlc.Querier
	requesterID  uuid.UUID
	deleteErr    error
	followAdded  int64
	counters     []sqlc.AdjustUserCountersParams
	deletedNotif sqlc.DeleteToggleNotificationParams
	addedNotif   sqlc.UpsertToggleNotificationParams
}

func (q *stubNotifQuerier) DeleteFollowRequestByIDAndTarget(context.Context, sqlc.DeleteFollowRequestByIDAndTargetParams) (uuid.UUID, error) {
	return q.requesterID, q.deleteErr
}
func (q *stubNotifQuerier) LockUsersOrdered(context.Context, []uuid.UUID) error { return nil }
func (q *stubNotifQuerier) CreateUserFollow(context.Context, sqlc.CreateUserFollowParams) (int64, error) {
	return q.followAdded, nil
}
func (q *stubNotifQuerier) AdjustUserCounters(_ context.Context, arg sqlc.AdjustUserCountersParams) error {
	q.counters = append(q.counters, arg)
	return nil
}
func (q *stubNotifQuerier) DeleteToggleNotification(_ context.Context, arg sqlc.DeleteToggleNotificationParams) error {
	q.deletedNotif = arg
	return nil
}
func (q *stubNotifQuerier) UpsertToggleNotification(_ context.Context, arg sqlc.UpsertToggleNotificationParams) error {
	q.addedNotif = arg
	return nil
}

func TestAcceptFollowRequestAtomicity(t *testing.T) {
	target := uuid.New()
	requester := uuid.New()
	reqID := uuid.New()

	q := &stubNotifQuerier{requesterID: requester, followAdded: 1}
	svc := NewService(q, &stubTx{}, &stubURLs{})

	if err := svc.AcceptFollowRequest(context.Background(), target, reqID); err != nil {
		t.Fatalf("unexpected accept error: %v", err)
	}
	if len(q.counters) != 2 {
		t.Fatalf("expected 2 counter updates (followers & following), got %d", len(q.counters))
	}
	if q.deletedNotif.NotifType != sqlc.NotificationTypeFollowRequest || q.addedNotif.NotifType != sqlc.NotificationTypeFollow {
		t.Fatalf("expected follow_request cleanup and follow notif upsert")
	}

	// Missing follow request returns 404.
	q.deleteErr = pgx.ErrNoRows
	if err := svc.AcceptFollowRequest(context.Background(), target, reqID); err == nil {
		t.Fatal("expected not found error")
	}
}
