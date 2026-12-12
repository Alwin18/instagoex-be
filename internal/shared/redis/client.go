package redisutil

import (
	"context"
	"fmt"

	"insta-go/config"

	"github.com/redis/go-redis/v9"
)

// NewClient initializes and pings a Redis-compatible client.
func NewClient(ctx context.Context, cfg *config.Config) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr: cfg.RedisAddr(),
	})

	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis (%s): %w", cfg.RedisAddr(), err)
	}
	return client, nil
}
