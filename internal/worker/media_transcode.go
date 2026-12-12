package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"go.uber.org/zap"
	"insta-go/internal/shared/db/sqlc"
	minioutil "insta-go/internal/shared/minio"
)

const TaskTypeMediaTranscode = "media:transcode"

// MediaTranscodePayload identifies the uploaded asset to post-process.
type MediaTranscodePayload struct {
	MediaID uuid.UUID `json:"media_id"`
}

// Enqueuer wraps asynq.Client for nil-safe task dispatching.
type Enqueuer struct {
	client *asynq.Client
}

// NewEnqueuer creates a task Enqueuer pointing to Redis/OneKey.
func NewEnqueuer(redisAddr string) *Enqueuer {
	return &Enqueuer{
		client: asynq.NewClient(asynq.RedisClientOpt{Addr: redisAddr}),
	}
}

// Close closes the underlying Asynq Redis connection.
func (e *Enqueuer) Close() error {
	if e == nil || e.client == nil {
		return nil
	}
	return e.client.Close()
}

// EnqueueMediaTranscode schedules async media post-processing.
func (e *Enqueuer) EnqueueMediaTranscode(ctx context.Context, mediaID uuid.UUID) error {
	if e == nil || e.client == nil {
		return nil
	}
	raw, err := json.Marshal(MediaTranscodePayload{MediaID: mediaID})
	if err != nil {
		return fmt.Errorf("marshal media transcode payload: %w", err)
	}
	task := asynq.NewTask(TaskTypeMediaTranscode, raw, asynq.MaxRetry(3))
	if _, err := e.client.EnqueueContext(ctx, task); err != nil {
		return fmt.Errorf("enqueue media transcode: %w", err)
	}
	return nil
}

// MediaHandler processes uploaded media (extracts video poster frame when ffmpeg is available).
type MediaHandler struct {
	q       sqlc.Querier
	storage *minioutil.Client
	log     *zap.Logger
}

// NewMediaHandler constructs a MediaHandler.
func NewMediaHandler(q sqlc.Querier, storage *minioutil.Client, log *zap.Logger) *MediaHandler {
	return &MediaHandler{q: q, storage: storage, log: log}
}

// ProcessTask handles media:transcode jobs.
func (h *MediaHandler) ProcessTask(ctx context.Context, t *asynq.Task) error {
	var p MediaTranscodePayload
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		return fmt.Errorf("unmarshal media transcode: %w", err)
	}

	asset, err := h.q.GetMediaAssetByID(ctx, p.MediaID)
	if err != nil {
		return fmt.Errorf("get media asset %s: %w", p.MediaID, err)
	}

	processedKey := asset.RawKey
	var posterKey *string

	if asset.Kind == sqlc.MediaKindReelVideo && h.storage != nil {
		if pk, err := h.tryExtractVideoPoster(ctx, asset); err != nil {
			h.log.Warn("skip video poster extraction", zap.String("media_id", asset.ID.String()), zap.Error(err))
		} else if pk != "" {
			posterKey = &pk
		}
	}

	if err := h.q.UpdateMediaProcessed(ctx, sqlc.UpdateMediaProcessedParams{
		ID:           asset.ID,
		ProcessedKey: &processedKey,
		PosterKey:    posterKey,
	}); err != nil {
		return fmt.Errorf("update media processed: %w", err)
	}
	return nil
}

func (h *MediaHandler) tryExtractVideoPoster(ctx context.Context, asset sqlc.MediaAsset) (string, error) {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", err
	}

	tmpDir, err := os.MkdirTemp("", "serambi-transcode-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmpDir)

	inPath := filepath.Join(tmpDir, "input")
	outPath := filepath.Join(tmpDir, "poster.jpg")
	if err := h.storage.DownloadFile(ctx, asset.RawKey, inPath); err != nil {
		return "", err
	}

	cmd := exec.CommandContext(ctx, ffmpegBin, "-y", "-i", inPath, "-ss", "00:00:00.5", "-vframes", "1", "-q:v", "3", outPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("ffmpeg poster: %w (%s)", err, string(out))
	}

	posterKey := fmt.Sprintf("processed/posters/%s.jpg", asset.ID.String())
	if err := h.storage.UploadFile(ctx, posterKey, outPath, "image/jpeg"); err != nil {
		return "", err
	}
	return posterKey, nil
}
