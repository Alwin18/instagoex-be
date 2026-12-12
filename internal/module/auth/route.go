package auth

import (
	"time"

	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// RegisterRoutes mounts /auth endpoints onto the API v1 router.
func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager, rdb *redis.Client, log *zap.Logger) {
	g := v1.Group("/auth")

	authLimit := middleware.RateLimit(rdb, log, "auth", 20, time.Minute)
	g.Post("/register", authLimit, h.Register)
	g.Post("/login", authLimit, h.Login)
	g.Post("/refresh-token", authLimit, h.Refresh)

	protected := middleware.AuthJWT(jwtMgr)
	g.Post("/logout", protected, h.Logout)
	g.Post("/change-password", protected, h.ChangePassword)
}
