package media

import (
	"time"

	"insta-go/internal/http/middleware"
	jwtutil "insta-go/internal/shared/jwt"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

func RegisterRoutes(v1 fiber.Router, h *Handler, jwtMgr *jwtutil.Manager, rdb *redis.Client, log *zap.Logger) {
	g := v1.Group("/uploads", middleware.AuthJWT(jwtMgr))
	g.Post("/presign", middleware.RateLimit(rdb, log, "upload_presign", 30, time.Minute), h.Presign)
	g.Post("/:id/complete", h.Complete)
}
