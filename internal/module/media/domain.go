package media

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
)

const (
	MaxImageBytes int64 = 15 * 1024 * 1024
	MaxVideoBytes int64 = 100 * 1024 * 1024
	MaxVoiceBytes int64 = 10 * 1024 * 1024
	PresignTTL          = 10 * time.Minute
)

type Storage interface {
	PresignPut(ctx context.Context, objectKey string, ttl time.Duration) (string, error)
	StatObject(ctx context.Context, objectKey string) (minio.ObjectInfo, error)
	PublicURL(objectKey string) string
}

type PresignRequest struct {
	Kind       string `json:"kind" validate:"required,oneof=avatar post_image story_media reel_video chat_media voice_note"`
	MimeType   string `json:"mime_type" validate:"required,max=64"`
	SizeBytes  int64  `json:"size_bytes" validate:"required,gt=0"`
	Width      int32  `json:"width" validate:"gte=0,lte=10000"`
	Height     int32  `json:"height" validate:"gte=0,lte=10000"`
	DurationMs *int32 `json:"duration_ms" validate:"omitempty,gte=0,lte=3600000"`
}

type PresignResponse struct {
	MediaID          uuid.UUID         `json:"media_id"`
	UploadURL        string            `json:"upload_url"`
	Method           string            `json:"method"`
	Headers          map[string]string `json:"headers"`
	ExpiresInSeconds int64             `json:"expires_in_seconds"`
}

type CompleteResponse struct {
	MediaID    uuid.UUID `json:"media_id"`
	Status     string    `json:"status"`
	PreviewURL string    `json:"preview_url"`
}
