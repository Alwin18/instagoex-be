package app

import (
	"context"
	"fmt"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/helmet"
	fiberlogger "github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"go.uber.org/zap"
	apphttp "insta-go/internal/http"
	"insta-go/internal/http/middleware"
	"insta-go/internal/shared/ws"
)

// App wraps the Fiber server and its dependency container.
type App struct {
	fiber     *fiber.App
	container *Container
	wsHub     *ws.Hub
}

// New constructs a configured Fiber App with middleware and module routes.
func New(c *Container) *App {
	f := fiber.New(fiber.Config{
		AppName:               "Serambi API",
		ReadTimeout:           15 * time.Second,
		WriteTimeout:          15 * time.Second,
		IdleTimeout:           60 * time.Second,
		DisableStartupMessage: c.Config.IsProd(),
		ErrorHandler:          middleware.NewErrorHandler(c.Logger),
	})

	f.Use(recover.New())
	f.Use(helmet.New())
	f.Use(cors.New(cors.Config{
		AllowOrigins:     c.Config.CORSOrigins,
		AllowMethods:     "GET,POST,PUT,PATCH,DELETE,OPTIONS",
		AllowHeaders:     "Origin,Content-Type,Authorization,X-Request-ID",
		AllowCredentials: true,
	}))
	f.Use(middleware.RequestID())
	f.Use(fiberlogger.New(fiberlogger.Config{
		Format:     "${time} | ${status} | ${latency} | ${ip} | ${respHeader:X-Request-ID} | ${method} ${path}\n",
		TimeFormat: "2006-01-02 15:04:05",
	}))

	wsHub := ws.NewHub(c.Redis, c.JWTMgr, c.Logger)

	apphttp.RegisterRoutes(f, apphttp.Deps{
		Querier:   c.Querier,
		TxRunner:  c.TxManager,
		JWTMgr:    c.JWTMgr,
		Redis:     c.Redis,
		MinIO:     c.MinIO,
		Enqueuer:  c.Enqueuer,
		WSHub:     wsHub,
		Validator: c.Validator,
		Logger:    c.Logger,
		PingDB: func(ctx *fiber.Ctx) error {
			return c.DBPool.Ping(ctx.UserContext())
		},
	})

	return &App{fiber: f, container: c, wsHub: wsHub}
}

// Run starts listening and performs graceful shutdown when ctx is canceled.
func (a *App) Run(ctx context.Context) error {
	a.wsHub.Start(ctx)
	stopWorkers := StartWorkers(ctx, a.container)
	defer stopWorkers()

	errCh := make(chan error, 1)
	go func() {
		addr := ":" + a.container.Config.AppPort
		a.container.Logger.Info("starting HTTP server", zap.String("addr", addr))
		if err := a.fiber.Listen(addr); err != nil {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		a.container.Logger.Info("shutting down HTTP server")
	case err := <-errCh:
		return fmt.Errorf("fiber listen: %w", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := a.fiber.ShutdownWithContext(shutdownCtx); err != nil {
		return fmt.Errorf("fiber shutdown: %w", err)
	}
	return nil
}
