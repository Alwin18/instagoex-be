package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"insta-go/config"
	"insta-go/internal/app"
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

	srv := app.New(container)
	if err := srv.Run(ctx); err != nil {
		log.Fatalf("run server: %v", err)
	}
}
