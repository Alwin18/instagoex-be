package user

import (
	"context"
	"errors"
	"testing"

	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"

	"github.com/google/uuid"
)

type stubTx struct{}

func (s *stubTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubURLs struct{}

func (s *stubURLs) PublicURL(k string) string {
	if k == "" {
		return ""
	}
	return "https://cdn.insta-go.id/" + k
}

type stubUserQuerier struct {
	sqlc.Querier
	targetUser     sqlc.GetUserByUsernameRow
	otherProfile   sqlc.GetUserProfileOtherRow
	blocked        bool
	isFollowing    bool
	followInserted int64
	upsertedReq    bool
	lastCounter    []sqlc.AdjustUserCountersParams
	lastNotif      sqlc.UpsertToggleNotificationParams
}

func (q *stubUserQuerier) GetUserByUsername(context.Context, string) (sqlc.GetUserByUsernameRow, error) {
	return q.targetUser, nil
}
func (q *stubUserQuerier) HasBlockBetween(context.Context, sqlc.HasBlockBetweenParams) (bool, error) {
	return q.blocked, nil
}
func (q *stubUserQuerier) LockUsersOrdered(context.Context, []uuid.UUID) error { return nil }
func (q *stubUserQuerier) IsFollowing(context.Context, sqlc.IsFollowingParams) (bool, error) {
	return q.isFollowing, nil
}
func (q *stubUserQuerier) UpsertFollowRequest(context.Context, sqlc.UpsertFollowRequestParams) (uuid.UUID, error) {
	q.upsertedReq = true
	return uuid.New(), nil
}
func (q *stubUserQuerier) CreateUserFollow(context.Context, sqlc.CreateUserFollowParams) (int64, error) {
	return q.followInserted, nil
}
func (q *stubUserQuerier) AdjustUserCounters(_ context.Context, arg sqlc.AdjustUserCountersParams) error {
	q.lastCounter = append(q.lastCounter, arg)
	return nil
}
func (q *stubUserQuerier) UpsertToggleNotification(_ context.Context, arg sqlc.UpsertToggleNotificationParams) error {
	q.lastNotif = arg
	return nil
}
func (q *stubUserQuerier) GetUserProfileOther(context.Context, sqlc.GetUserProfileOtherParams) (sqlc.GetUserProfileOtherRow, error) {
	return q.otherProfile, nil
}

func TestFollowPrivateVsPublicAndBlocked(t *testing.T) {
	viewer := uuid.New()
	target := uuid.New()

	// Private user creates follow_request instead of direct follow.
	q := &stubUserQuerier{
		targetUser: sqlc.GetUserByUsernameRow{ID: target, Username: "tari", IsPrivate: true},
	}
	svc := NewService(q, &stubTx{}, &stubURLs{})

	res, err := svc.Follow(context.Background(), viewer, "tari")
	if err != nil {
		t.Fatalf("unexpected follow error: %v", err)
	}
	if res.Status != "requested" || !q.upsertedReq || q.lastNotif.NotifType != sqlc.NotificationTypeFollowRequest {
		t.Fatalf("expected requested private follow, got %+v upserted=%v", res, q.upsertedReq)
	}

	// Public user increments follower/following counters and sends follow notification.
	q2 := &stubUserQuerier{
		targetUser:     sqlc.GetUserByUsernameRow{ID: target, Username: "raka", IsPrivate: false},
		followInserted: 1,
	}
	svc2 := NewService(q2, &stubTx{}, &stubURLs{})
	res2, err := svc2.Follow(context.Background(), viewer, "raka")
	if err != nil {
		t.Fatalf("unexpected public follow error: %v", err)
	}
	if res2.Status != "following" || len(q2.lastCounter) != 2 || q2.lastNotif.NotifType != sqlc.NotificationTypeFollow {
		t.Fatalf("expected following with 2 counter updates, got %+v", res2)
	}

	// Blocked target fails with 403 USER_BLOCKED.
	q2.blocked = true
	_, err = svc2.Follow(context.Background(), viewer, "raka")
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != constants.ErrCodeUserBlocked {
		t.Fatalf("expected USER_BLOCKED, got %v", err)
	}
}

func TestPrivateProfileBlocksOtherPosts(t *testing.T) {
	viewer := uuid.New()
	target := uuid.New()
	q := &stubUserQuerier{
		otherProfile: sqlc.GetUserProfileOtherRow{
			ID:          target,
			Username:    "privat",
			IsPrivate:   true,
			IsFollowing: false,
		},
	}
	svc := NewService(q, &stubTx{}, &stubURLs{})
	_, _, err := svc.ListProfilePosts(context.Background(), viewer, "privat", false, "grid", "", 18)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != constants.ErrCodeAccountPrivate {
		t.Fatalf("expected ACCOUNT_PRIVATE, got %v", err)
	}
}
