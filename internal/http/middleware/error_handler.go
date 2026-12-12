package middleware

import (
	"errors"

	"insta-go/internal/shared/constants"
	apperr "insta-go/internal/shared/errors"
	"insta-go/internal/shared/logger"
	"insta-go/internal/shared/response"

	"github.com/gofiber/fiber/v2"
	"go.uber.org/zap"
)

// NewErrorHandler maps AppError, Fiber errors, and unexpected failures into ApiResponse JSON.
func NewErrorHandler(log *zap.Logger) fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		if appErr, ok := errors.AsType[*apperr.AppError](err); ok {
			if appErr.Status >= 500 && appErr.Err != nil {
				logger.WithRequestID(c.UserContext(), log).Error("internal error",
					zap.String("method", c.Method()),
					zap.String("path", c.Path()),
					zap.Error(appErr.Err),
				)
			}
			return response.Fail(c, appErr.Status, appErr.Code, appErr.Message, appErr.Errors)
		}

		if fiberErr, ok := errors.AsType[*fiber.Error](err); ok {
			code := constants.ErrCodeInternal
			switch fiberErr.Code {
			case fiber.StatusNotFound:
				code = constants.ErrCodeNotFound
			case fiber.StatusBadRequest:
				code = constants.ErrCodeValidation
			}
			return response.Fail(c, fiberErr.Code, code, fiberErr.Message, nil)
		}

		logger.WithRequestID(c.UserContext(), log).Error("unhandled error",
			zap.String("method", c.Method()),
			zap.String("path", c.Path()),
			zap.Error(err),
		)
		return response.Fail(c, fiber.StatusInternalServerError, constants.ErrCodeInternal, "Terjadi kesalahan pada server", nil)
	}
}
