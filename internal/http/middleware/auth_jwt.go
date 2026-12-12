package middleware

import (
	"fmt"
	"strings"

	"insta-go/internal/shared/constants"
	apperr "insta-go/internal/shared/errors"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// AuthJWT validates the Bearer JWT access token and attaches user ID to Locals.
func AuthJWT(jwtMgr *jwtutil.Manager) fiber.Handler {
	return func(c *fiber.Ctx) error {
		header := c.Get("Authorization")
		if header == "" || !strings.HasPrefix(header, "Bearer ") {
			return apperr.Unauthorized(constants.ErrCodeUnauthorized, "Token autentikasi tidak ditemukan")
		}

		tokenStr := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		claims, err := jwtMgr.ParseAccessToken(tokenStr)
		if err != nil {
			if err == jwtutil.ErrTokenExpired {
				return apperr.Unauthorized(constants.ErrCodeTokenExpired, "Sesi telah berakhir, silakan perbarui token")
			}
			return apperr.Unauthorized(constants.ErrCodeUnauthorized, "Token tidak valid")
		}

		c.Locals(string(constants.ContextKeyUserID), claims.UserID)
		return c.Next()
	}
}

// MustUserID extracts the authenticated user UUID set by AuthJWT middleware.
func MustUserID(c *fiber.Ctx) (uuid.UUID, error) {
	raw := c.Locals(string(constants.ContextKeyUserID))
	uid, ok := raw.(uuid.UUID)
	if !ok || uid == uuid.Nil {
		return uuid.Nil, fmt.Errorf("missing user id in fiber locals")
	}
	return uid, nil
}
