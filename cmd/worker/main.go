package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/hibiken/asynq"
	"go.uber.org/zap"
	"insta-go/config"
	"insta-go/internal/app"
	"insta-go/internal/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	container, err := app.NewContainer(ctx, cfg)
	if err != nil {
		log.Fatalf("init container: %v", err)
	}
	defer container.Close()

	redisOpt := asynq.RedisClientOpt{Addr: cfg.RedisAddr()}
	srv := asynq.NewServer(redisOpt, asynq.Config{
		Concurrency: 5,
		Queues: map[string]int{
			"default": 10,
		},
	})

	mux := asynq.NewServeMux()
	mux.Handle(worker.TaskTypeMediaTranscode, worker.NewMediaHandler(container.Querier, container.MinIO, container.Logger))
	mux.Handle(worker.TaskTypeExpiryCleanup, worker.NewExpiryHandler(container.Querier, container.Logger))
	mux.Handle(worker.TaskTypeNotificationFanout, worker.NewNotificationHandler(container.Querier))

	scheduler := asynq.NewScheduler(redisOpt, nil)
	if _, err := scheduler.Register("@every 5m", asynq.NewTask(worker.TaskTypeExpiryCleanup, nil)); err != nil {
		container.Logger.Fatal("register expiry cleanup cron", zap.Error(err))
	}

	if err := scheduler.Start(); err != nil {
		container.Logger.Fatal("start asynq scheduler", zap.Error(err))
	}
	defer scheduler.Shutdown()

	errCh := make(chan error, 1)
	go func() {
		container.Logger.Info("starting Asynq worker server", zap.String("redis", cfg.RedisAddr()))
		if err := srv.Run(mux); err != nil {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		container.Logger.Info("shutting down Asynq worker")
		srv.Shutdown()
	case err := <-errCh:
		container.Logger.Fatal("asynq worker error", zap.Error(err))
	}
}
