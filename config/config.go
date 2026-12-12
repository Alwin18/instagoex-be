package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config holds runtime configuration loaded from environment variables.
type Config struct {
	AppPort             string
	AppEnv              string
	MaxDBConnections    int32
	MinDBConnections    int32
	DBMaxIdleTime       time.Duration
	DatabaseURL         string
	RedisHost           string
	RedisPort           string
	MinIOEndpoint       string
	MinIOPublicEndpoint string
	MinIOAccessKey      string
	MinIOSecretKey      string
	MinIOUseSSL         bool
	MinIOBucket         string
	JWTSecret           string
	JWTAccessTokenTTL   time.Duration
	JWTRefreshTokenTTL  time.Duration
	CORSOrigins         string
}

// Load reads .env if present and parses required application configuration.
func Load() (*Config, error) {
	_ = godotenv.Load()

	maxConns, err := getEnvInt32("MAX_DB_CONNECTIONS", 10)
	if err != nil {
		return nil, err
	}
	minConns, err := getEnvInt32("MIN_DB_CONNECTIONS", 2)
	if err != nil {
		return nil, err
	}
	idleTime, err := getEnvDuration("DB_MAX_IDLE_TIME", 5*time.Minute)
	if err != nil {
		return nil, err
	}
	accessMins, err := getEnvInt32("JWT_ACCESS_TOKEN_TTL", 15)
	if err != nil {
		return nil, err
	}
	refreshDays, err := getEnvInt32("JWT_REFRESH_TOKEN_TTL", 7)
	if err != nil {
		return nil, err
	}
	useSSL, err := getEnvBool("MINIO_USE_SSL", false)
	if err != nil {
		return nil, err
	}

	cfg := &Config{
		AppPort:             getEnvString("APP_PORT", "8080"),
		AppEnv:              getEnvString("APP_ENV", "local"),
		MaxDBConnections:    maxConns,
		MinDBConnections:    minConns,
		DBMaxIdleTime:       idleTime,
		DatabaseURL:         os.Getenv("DATABASE_URL"),
		RedisHost:           getEnvString("REDIS_HOST", "localhost"),
		RedisPort:           getEnvString("REDIS_PORT", "6380"),
		MinIOEndpoint:       os.Getenv("MINIO_ENDPOINT"),
		MinIOPublicEndpoint: os.Getenv("MINIO_PUBLIC_ENDPOINT"),
		MinIOAccessKey:      os.Getenv("MINIO_ACCESS_KEY"),
		MinIOSecretKey:      os.Getenv("MINIO_SECRET_KEY"),
		MinIOUseSSL:         useSSL,
		MinIOBucket:         getEnvString("MINIO_BUCKET", "insta-go"),
		JWTSecret:           os.Getenv("JWT_SECRET"),
		JWTAccessTokenTTL:   time.Duration(accessMins) * time.Minute,
		JWTRefreshTokenTTL:  time.Duration(refreshDays) * 24 * time.Hour,
		CORSOrigins:         getEnvString("CORS_ORIGINS", "http://localhost:3000"),
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("config: DATABASE_URL is required")
	}
	if len(c.JWTSecret) < 16 {
		return fmt.Errorf("config: JWT_SECRET must be at least 16 characters")
	}
	return nil
}

// IsProd reports whether the application runs in production mode.
func (c *Config) IsProd() bool {
	return c.AppEnv == "production" || c.AppEnv == "prod"
}

// RedisAddr returns host:port for Redis connections.
func (c *Config) RedisAddr() string {
	return c.RedisHost + ":" + c.RedisPort
}

func getEnvString(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt32(key string, fallback int32) (int32, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("config: parse %s: %w", key, err)
	}
	return int32(n), nil
}

func getEnvDuration(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("config: parse %s: %w", key, err)
	}
	return d, nil
}

func getEnvBool(key string, fallback bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("config: parse %s: %w", key, err)
	}
	return b, nil
}
