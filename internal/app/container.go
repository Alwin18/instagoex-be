package app

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"insta-go/config"
	"insta-go/internal/shared/db"
	"insta-go/internal/shared/db/sqlc"
	jwtutil "insta-go/internal/shared/jwt"
	"insta-go/internal/shared/logger"
	minioutil "insta-go/internal/shared/minio"
	redisutil "insta-go/internal/shared/redis"
	"insta-go/internal/shared/validator"
	"insta-go/internal/worker"
)

// Container holds shared infrastructure clients and singletons for the API lifecycle.
type Container struct {
	Config    *config.Config
	Logger    *zap.Logger
	DBPool    *pgxpool.Pool
	TxManager *db.TxManager
	Querier   *sqlc.Queries
	Redis     *redis.Client
	MinIO     *minioutil.Client
	Enqueuer  *worker.Enqueuer
	JWTMgr    *jwtutil.Manager
	Validator *validator.Validator
}

// NewContainer initializes all external connections and shared helpers cleanly.
func NewContainer(ctx context.Context, cfg *config.Config) (*Container, error) {
	log, err := logger.New(cfg.IsProd())
	if err != nil {
		return nil, fmt.Errorf("init logger: %w", err)
	}

	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		_ = log.Sync()
		return nil, err
	}

	rdb, err := redisutil.NewClient(ctx, cfg)
	if err != nil {
		pool.Close()
		_ = log.Sync()
		return nil, err
	}

	minioClient, err := minioutil.NewClient(ctx, cfg)
	if err != nil {
		_ = rdb.Close()
		pool.Close()
		_ = log.Sync()
		return nil, err
	}

	val, err := validator.New()
	if err != nil {
		_ = rdb.Close()
		pool.Close()
		_ = log.Sync()
		return nil, fmt.Errorf("init validator: %w", err)
	}

	return &Container{
		Config:    cfg,
		Logger:    log,
		DBPool:    pool,
		TxManager: db.NewTxManager(pool),
		Querier:   sqlc.New(pool),
		Redis:     rdb,
		MinIO:     minioClient,
		Enqueuer:  worker.NewEnqueuer(cfg.RedisAddr()),
		JWTMgr:    jwtutil.NewManager(cfg.JWTSecret, cfg.JWTAccessTokenTTL, cfg.JWTRefreshTokenTTL),
		Validator: val,
	}, nil
}

// Close releases all pooled resources during shutdown.
func (c *Container) Close() {
	if c.Enqueuer != nil {
		_ = c.Enqueuer.Close()
	}
	if c.Redis != nil {
		_ = c.Redis.Close()
	}
	if c.DBPool != nil {
		c.DBPool.Close()
	}
	if c.Logger != nil {
		_ = c.Logger.Sync()
	}
}
