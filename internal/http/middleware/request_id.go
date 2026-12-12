package middleware

import (
	"context"

	"insta-go/internal/shared/constants"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/requestid"
)

// RequestID generates or forwards X-Request-ID and injects it into UserContext.
func RequestID() fiber.Handler {
	base := requestid.New(requestid.Config{
		Header: "X-Request-ID",
	})

	return func(c *fiber.Ctx) error {
		if err := base(c); err != nil {
			return err
		}
		if reqID, ok := c.Locals(requestid.ConfigDefault.ContextKey).(string); ok && reqID != "" {
			ctx := context.WithValue(c.UserContext(), constants.ContextKeyRequestID, reqID)
			c.SetUserContext(ctx)
		}
		return nil
	}
}
