package worker

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/zap"
	"insta-go/internal/shared/db/sqlc"
)

type stubExpiryQuerier struct {
	sqlc.Querier
	storiesArchived int64
	notesDeleted    int64
	mediaDeleted    int64
	tokensDeleted   int64
	failOnNotes     bool
}

func (q *stubExpiryQuerier) ArchiveExpiredStories(context.Context) (int64, error) {
	return q.storiesArchived, nil
}
func (q *stubExpiryQuerier) DeleteExpiredNotes(context.Context) (int64, error) {
	if q.failOnNotes {
		return 0, errors.New("db error")
	}
	return q.notesDeleted, nil
}
func (q *stubExpiryQuerier) DeleteStalePendingMedia(context.Context) (int64, error) {
	return q.mediaDeleted, nil
}
func (q *stubExpiryQuerier) DeleteStaleRefreshTokens(context.Context) (int64, error) {
	return q.tokensDeleted, nil
}

func TestExpiryCleanupRunOnce(t *testing.T) {
	q := &stubExpiryQuerier{
		storiesArchived: 3,
		notesDeleted:    2,
		mediaDeleted:    1,
		tokensDeleted:   5,
	}
	h := NewExpiryHandler(q, zap.NewNop())

	if err := h.RunOnce(context.Background()); err != nil {
		t.Fatalf("unexpected cleanup error: %v", err)
	}

	q.failOnNotes = true
	if err := h.RunOnce(context.Background()); err == nil {
		t.Fatal("expected error propagation when note cleanup fails")
	}
}
