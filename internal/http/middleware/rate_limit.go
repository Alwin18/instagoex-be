package middleware

import (
	"fmt"
	"time"

	apperr "insta-go/internal/shared/errors"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// RateLimit enforces a Redis-backed fixed-window rate limit per client IP and route scope.
func RateLimit(rdb *redis.Client, log *zap.Logger, scope string, maxReq int64, window time.Duration) fiber.Handler {
	return func(c *fiber.Ctx) error {
		if rdb == nil {
			return c.Next()
		}

		key := fmt.Sprintf("rl:%s:%s", scope, c.IP())
		ctx := c.UserContext()

		count, err := rdb.Incr(ctx, key).Result()
		if err != nil {
			// Fail-open on transient Redis error so auth stays available.
			log.Warn("rate limiter redis error", zap.String("scope", scope), zap.Error(err))
			return c.Next()
		}
		if count == 1 {
			_ = rdb.Expire(ctx, key, window).Err()
		}
		if count > maxReq {
			return apperr.RateLimited("Terlalu banyak percobaan, silakan coba lagi sebentar")
		}
		return c.Next()
	}
}
