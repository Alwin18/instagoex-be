package logger

import (
	"context"

	"insta-go/internal/shared/constants"

	"go.uber.org/zap"
)

// New builds a Zap logger configured for production JSON or local development output.
func New(isProd bool) (*zap.Logger, error) {
	if isProd {
		return zap.NewProduction()
	}
	return zap.NewDevelopment()
}

// WithRequestID attaches X-Request-ID from context if present.
func WithRequestID(ctx context.Context, log *zap.Logger) *zap.Logger {
	if reqID, ok := ctx.Value(constants.ContextKeyRequestID).(string); ok && reqID != "" {
		return log.With(zap.String("request_id", reqID))
	}
	return log
}
