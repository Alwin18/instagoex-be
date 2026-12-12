package reel

import (
	"context"
	"testing"

	"insta-go/internal/shared/db/sqlc"

	"github.com/google/uuid"
)

type stubTx struct{}

func (s *stubTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubURLs struct{}

func (s *stubURLs) PublicURL(k string) string { return "https://cdn.insta-go.id/" + k }

type stubReelQuerier struct {
	sqlc.Querier
	detail     sqlc.GetReelDetailRow
	insertRows int64
	likesDelta int32
}

func (q *stubReelQuerier) GetReelDetail(context.Context, sqlc.GetReelDetailParams) (sqlc.GetReelDetailRow, error) {
	return q.detail, nil
}
func (q *stubReelQuerier) InsertReelLike(context.Context, sqlc.InsertReelLikeParams) (int64, error) {
	return q.insertRows, nil
}
func (q *stubReelQuerier) UpsertToggleNotification(context.Context, sqlc.UpsertToggleNotificationParams) error {
	return nil
}
func (q *stubReelQuerier) AdjustReelCounts(_ context.Context, arg sqlc.AdjustReelCountsParams) error {
	q.likesDelta += arg.LikesDelta
	return nil
}

func TestReelFeedModeAndIdempotentLike(t *testing.T) {
	author := uuid.New()
	viewer := uuid.New()
	rid := uuid.New()
	q := &stubReelQuerier{
		detail: sqlc.GetReelDetailRow{ID: rid, AuthorID: author, IsPrivate: false},
	}
	svc := NewService(q, &stubTx{}, &stubURLs{})

	if _, _, err := svc.Feed(context.Background(), viewer, "unknown", "", 10); err == nil {
		t.Fatal("expected validation error for unknown feed mode")
	}

	q.insertRows = 0
	if err := svc.SetLike(context.Background(), viewer, rid, true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.likesDelta != 0 {
		t.Fatalf("expected 0 delta on duplicate reel like, got %d", q.likesDelta)
	}

	q.insertRows = 1
	if err := svc.SetLike(context.Background(), viewer, rid, true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.likesDelta != 1 {
		t.Fatalf("expected +1 delta on new reel like, got %d", q.likesDelta)
	}
}
