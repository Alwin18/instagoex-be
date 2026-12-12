package worker

import (
	"context"
	"fmt"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"
	"insta-go/internal/shared/db/sqlc"
)

const TaskTypeExpiryCleanup = "expiry:cleanup"

// ExpiryHandler archives expired 24h stories and prunes expired notes, stale pending media, and old tokens.
type ExpiryHandler struct {
	q   sqlc.Querier
	log *zap.Logger
}

// NewExpiryHandler constructs an ExpiryHandler.
func NewExpiryHandler(q sqlc.Querier, log *zap.Logger) *ExpiryHandler {
	return &ExpiryHandler{q: q, log: log}
}

// ProcessTask satisfies asynq.Handler.
func (h *ExpiryHandler) ProcessTask(ctx context.Context, _ *asynq.Task) error {
	return h.RunOnce(ctx)
}

// RunOnce executes one full cleanup pass (never deletes stories so Highlights stay intact).
func (h *ExpiryHandler) RunOnce(ctx context.Context) error {
	archivedStories, err := h.q.ArchiveExpiredStories(ctx)
	if err != nil {
		return fmt.Errorf("archive expired stories: %w", err)
	}
	deletedNotes, err := h.q.DeleteExpiredNotes(ctx)
	if err != nil {
		return fmt.Errorf("delete expired notes: %w", err)
	}
	deletedMedia, err := h.q.DeleteStalePendingMedia(ctx)
	if err != nil {
		return fmt.Errorf("delete stale pending media: %w", err)
	}
	deletedTokens, err := h.q.DeleteStaleRefreshTokens(ctx)
	if err != nil {
		return fmt.Errorf("delete stale refresh tokens: %w", err)
	}

	if h.log != nil && (archivedStories+deletedNotes+deletedMedia+deletedTokens > 0) {
		h.log.Info("expiry cleanup completed",
			zap.Int64("archived_stories", archivedStories),
			zap.Int64("deleted_notes", deletedNotes),
			zap.Int64("deleted_pending_media", deletedMedia),
			zap.Int64("deleted_tokens", deletedTokens),
		)
	}
	return nil
}
