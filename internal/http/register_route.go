package http

import (
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"insta-go/internal/module/auth"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	jwtutil "insta-go/internal/shared/jwt"
	"insta-go/internal/shared/response"
	"insta-go/internal/shared/validator"
)

// Deps bundles shared dependencies injected into module routers.
type Deps struct {
	Querier   sqlc.Querier
	TxRunner  db.TxRunner
	JWTMgr    *jwtutil.Manager
	Redis     *redis.Client
	Validator *validator.Validator
	Logger    *zap.Logger
	PingDB    func(ctx *fiber.Ctx) error
}

// RegisterRoutes mounts health check and all versioned module endpoints.
func RegisterRoutes(app *fiber.App, d Deps) {
	app.Get("/health", func(c *fiber.Ctx) error {
		if d.PingDB != nil {
			if err := d.PingDB(c); err != nil {
				return response.Fail(c, fiber.StatusServiceUnavailable, "DB_UNAVAILABLE", "Database tidak terjangkau", nil)
			}
		}
		return response.OK(c, "OK", fiber.Map{"status": "healthy"})
	})

	v1 := app.Group("/api/v1")

	authSvc := auth.NewService(d.Querier, d.TxRunner, d.JWTMgr)
	authHandler := auth.NewHandler(authSvc, d.Validator)
	auth.RegisterRoutes(v1, authHandler, d.JWTMgr, d.Redis, d.Logger)
}
