package post

import (
	"context"
	"errors"
	"testing"

	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	apperr "insta-go/internal/shared/errors"

	"github.com/google/uuid"
)

type stubTx struct{}

func (s *stubTx) RunInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	return fn(ctx)
}

type stubURLs struct{}

func (s *stubURLs) PublicURL(k string) string { return "https://cdn.insta-go.id/" + k }

type stubPostQuerier struct {
	sqlc.Querier
	detail          sqlc.GetPostDetailRow
	comment         sqlc.GetCommentByIDRow
	postByID        sqlc.GetPostByIDRow
	likeInsertCount int64
	likeDelta       int32
	deletedCount    int64
	commentsDelta   int32
}

func (q *stubPostQuerier) GetPostDetail(context.Context, sqlc.GetPostDetailParams) (sqlc.GetPostDetailRow, error) {
	return q.detail, nil
}
func (q *stubPostQuerier) InsertPostLike(context.Context, sqlc.InsertPostLikeParams) (int64, error) {
	return q.likeInsertCount, nil
}
func (q *stubPostQuerier) UpsertToggleNotification(context.Context, sqlc.UpsertToggleNotificationParams) error {
	return nil
}
func (q *stubPostQuerier) AdjustPostCounts(_ context.Context, arg sqlc.AdjustPostCountsParams) error {
	q.likeDelta += arg.LikesDelta
	q.commentsDelta += arg.CommentsDelta
	return nil
}
func (q *stubPostQuerier) GetCommentByID(context.Context, uuid.UUID) (sqlc.GetCommentByIDRow, error) {
	return q.comment, nil
}
func (q *stubPostQuerier) GetPostByID(context.Context, uuid.UUID) (sqlc.GetPostByIDRow, error) {
	return q.postByID, nil
}
func (q *stubPostQuerier) SoftDeleteCommentTree(context.Context, uuid.UUID) (int64, error) {
	return q.deletedCount, nil
}

func TestSetLikeIdempotentAndVisibilityGuard(t *testing.T) {
	author := uuid.New()
	viewer := uuid.New()
	postID := uuid.New()

	q := &stubPostQuerier{
		detail: sqlc.GetPostDetailRow{
			ID: postID, AuthorID: author, Status: sqlc.PostStatusPublished,
			Audience: sqlc.ContentAudienceCloseFriends, IsCloseFriend: false,
		},
	}
	svc := NewService(q, &stubTx{}, &stubURLs{})

	// Non-close-friend cannot like a close_friends post.
	err := svc.SetLike(context.Background(), viewer, postID, true)
	var appErr *apperr.AppError
	if !errors.As(err, &appErr) || appErr.Code != constants.ErrCodeForbidden {
		t.Fatalf("expected FORBIDDEN on close_friends post, got %v", err)
	}

	// Duplicate like does not increment likes_count when InsertPostLike returns 0 rows.
	q.detail.IsCloseFriend = true
	q.likeInsertCount = 0
	if err := svc.SetLike(context.Background(), viewer, postID, true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.likeDelta != 0 {
		t.Fatalf("expected 0 like delta on duplicate like, got %d", q.likeDelta)
	}

	q.likeInsertCount = 1
	if err := svc.SetLike(context.Background(), viewer, postID, true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.likeDelta != 1 {
		t.Fatalf("expected +1 like delta, got %d", q.likeDelta)
	}
}

func TestDeleteCommentDecrementsTreeCount(t *testing.T) {
	postAuthor := uuid.New()
	commentAuthor := uuid.New()
	stranger := uuid.New()
	postID := uuid.New()
	commentID := uuid.New()

	q := &stubPostQuerier{
		comment:      sqlc.GetCommentByIDRow{ID: commentID, AuthorID: commentAuthor, PostID: db.ToPGUUIDVal(postID)},
		postByID:     sqlc.GetPostByIDRow{ID: postID, AuthorID: postAuthor},
		deletedCount: 3, // parent + 2 replies
	}
	svc := NewService(q, &stubTx{}, &stubURLs{})

	if err := svc.DeleteComment(context.Background(), stranger, commentID); err == nil {
		t.Fatal("expected forbidden for stranger")
	}
	if err := svc.DeleteComment(context.Background(), postAuthor, commentID); err != nil {
		t.Fatalf("unexpected error for post author: %v", err)
	}
	if q.commentsDelta != -3 {
		t.Fatalf("expected -3 comments delta, got %d", q.commentsDelta)
	}
}
