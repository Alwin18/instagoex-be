package media

import (
	"context"
	"testing"
	"time"

	"insta-go/internal/shared/constants"
	"insta-go/internal/shared/db/sqlc"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

type stubStorage struct {
	statSize int64
	statErr  error
}

func (s *stubStorage) PresignPut(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://minio.local/insta-go/" + key + "?sig=ok", nil
}
func (s *stubStorage) StatObject(_ context.Context, _ string) (minio.ObjectInfo, error) {
	if s.statErr != nil {
		return minio.ObjectInfo{}, s.statErr
	}
	return minio.ObjectInfo{Size: s.statSize}, nil
}
func (s *stubStorage) PublicURL(key string) string {
	return "https://cdn.insta-go.id/" + key
}

type stubMediaQuerier struct {
	sqlc.Querier
	asset      sqlc.MediaAsset
	getErr     error
	createCall sqlc.CreateMediaAssetParams
}

func (q *stubMediaQuerier) CreateMediaAsset(_ context.Context, arg sqlc.CreateMediaAssetParams) (sqlc.MediaAsset, error) {
	q.createCall = arg
	return sqlc.MediaAsset{ID: arg.ID, OwnerID: arg.OwnerID, Kind: arg.Kind, RawKey: arg.RawKey, Status: sqlc.MediaStatusPending}, nil
}

func (q *stubMediaQuerier) GetMediaAssetByID(_ context.Context, _ uuid.UUID) (sqlc.MediaAsset, error) {
	return q.asset, q.getErr
}

func (q *stubMediaQuerier) MarkMediaAssetReady(_ context.Context, arg sqlc.MarkMediaAssetReadyParams) (sqlc.MediaAsset, error) {
	return sqlc.MediaAsset{
		ID:           arg.ID,
		OwnerID:      arg.OwnerID,
		RawKey:       q.asset.RawKey,
		ProcessedKey: arg.ProcessedKey,
		SizeBytes:    arg.SizeBytes,
		Status:       sqlc.MediaStatusReady,
	}, nil
}

func TestPresignValidationAndKeyGeneration(t *testing.T) {
	q := &stubMediaQuerier{}
	svc := NewService(q, &stubStorage{}, nil)
	uid := uuid.New()

	// Reject video MIME for avatar
	if _, err := svc.Presign(context.Background(), uid, PresignRequest{
		Kind: "avatar", MimeType: "video/mp4", SizeBytes: 1024,
	}); err == nil {
		t.Fatal("expected validation error for video avatar")
	}

	// Reject oversized image
	if _, err := svc.Presign(context.Background(), uid, PresignRequest{
		Kind: "post_image", MimeType: "image/jpeg", SizeBytes: constants.MaxImageBytes + 1,
	}); err == nil {
		t.Fatal("expected size limit error")
	}

	res, err := svc.Presign(context.Background(), uid, PresignRequest{
		Kind: "post_image", MimeType: "image/jpeg", SizeBytes: 2048, Width: 1080, Height: 1350,
	})
	if err != nil {
		t.Fatalf("unexpected presign error: %v", err)
	}
	if res.Method != "PUT" || q.createCall.OwnerID != uid || res.MediaID != q.createCall.ID {
		t.Fatalf("unexpected presign output: %+v", res)
	}
}

func TestCompleteOwnershipAndStat(t *testing.T) {
	owner := uuid.New()
	other := uuid.New()
	mediaID := uuid.New()
	q := &stubMediaQuerier{
		asset: sqlc.MediaAsset{ID: mediaID, OwnerID: owner, RawKey: "raw/post_image/a/b.jpg"},
	}
	svc := NewService(q, &stubStorage{statSize: 4096}, nil)

	if _, err := svc.Complete(context.Background(), other, mediaID); err == nil || err.Error() == "" {
		t.Fatal("expected forbidden error for non-owner")
	}
	_ = constants.ErrCodeForbidden

	res, err := svc.Complete(context.Background(), owner, mediaID)
	if err != nil {
		t.Fatalf("unexpected complete error: %v", err)
	}
	if res.Status != "ready" || res.PreviewURL != "https://cdn.insta-go.id/raw/post_image/a/b.jpg" {
		t.Fatalf("unexpected complete response: %+v", res)
	}
}
