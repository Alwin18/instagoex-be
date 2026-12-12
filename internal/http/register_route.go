package http

import (
	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"insta-go/internal/module/auth"
	"insta-go/internal/module/chat"
	"insta-go/internal/module/explore"
	"insta-go/internal/module/live"
	"insta-go/internal/module/media"
	"insta-go/internal/module/notification"
	"insta-go/internal/module/post"
	"insta-go/internal/module/reel"
	"insta-go/internal/module/story"
	"insta-go/internal/module/user"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	jwtutil "insta-go/internal/shared/jwt"
	minioutil "insta-go/internal/shared/minio"
	"insta-go/internal/shared/response"
	"insta-go/internal/shared/validator"
	"insta-go/internal/shared/ws"
	"insta-go/internal/worker"
)

// Deps bundles shared dependencies injected into module routers.
type Deps struct {
	Querier   sqlc.Querier
	TxRunner  db.TxRunner
	JWTMgr    *jwtutil.Manager
	Redis     *redis.Client
	MinIO     *minioutil.Client
	Enqueuer  *worker.Enqueuer
	WSHub     *ws.Hub
	Validator *validator.Validator
	Logger    *zap.Logger
	PingDB    func(ctx *fiber.Ctx) error
}

// RegisterRoutes mounts health check, WebSocket /ws, and all 10 versioned module routers.
func RegisterRoutes(app *fiber.App, d Deps) {
	app.Get("/health", func(c *fiber.Ctx) error {
		if d.PingDB != nil {
			if err := d.PingDB(c); err != nil {
				return response.Fail(c, fiber.StatusServiceUnavailable, "DB_UNAVAILABLE", "Database tidak terjangkau", nil)
			}
		}
		return response.OK(c, "OK", fiber.Map{"status": "healthy"})
	})

	if d.WSHub != nil {
		app.Use("/ws", d.WSHub.UpgradeMiddleware())
		app.Get("/ws", websocket.New(d.WSHub.HandleConn))
	}

	v1 := app.Group("/api/v1")

	authSvc := auth.NewService(d.Querier, d.TxRunner, d.JWTMgr)
	auth.RegisterRoutes(v1, auth.NewHandler(authSvc, d.Validator), d.JWTMgr, d.Redis, d.Logger)

	mediaSvc := media.NewService(d.Querier, d.MinIO, d.Enqueuer)
	media.RegisterRoutes(v1, media.NewHandler(mediaSvc, d.Validator), d.JWTMgr, d.Redis, d.Logger)

	userSvc := user.NewService(d.Querier, d.TxRunner, d.MinIO)
	user.RegisterRoutes(v1, user.NewHandler(userSvc, d.Validator), d.JWTMgr)

	postSvc := post.NewService(d.Querier, d.TxRunner, d.MinIO)
	post.RegisterRoutes(v1, post.NewHandler(postSvc, d.Validator), d.JWTMgr)

	notifSvc := notification.NewService(d.Querier, d.TxRunner, d.MinIO)
	notification.RegisterRoutes(v1, notification.NewHandler(notifSvc, d.Validator), d.JWTMgr)

	storySvc := story.NewService(d.Querier, d.TxRunner, d.MinIO)
	story.RegisterRoutes(v1, story.NewHandler(storySvc, d.Validator), d.JWTMgr)

	exploreSvc := explore.NewService(d.Querier, d.MinIO)
	explore.RegisterRoutes(v1, explore.NewHandler(exploreSvc), d.JWTMgr)

	reelSvc := reel.NewService(d.Querier, d.TxRunner, d.MinIO)
	reel.RegisterRoutes(v1, reel.NewHandler(reelSvc, d.Validator), d.JWTMgr)

	chatSvc := chat.NewService(d.Querier, d.TxRunner, d.MinIO, d.Redis, d.WSHub)
	chat.RegisterRoutes(v1, chat.NewHandler(chatSvc, d.Validator), d.JWTMgr)

	liveSvc := live.NewService(d.Querier, d.TxRunner, d.MinIO, d.JWTMgr, d.WSHub)
	live.RegisterRoutes(v1, live.NewHandler(liveSvc, d.Validator), d.JWTMgr)
}
