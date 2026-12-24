// Package config loads the settings of the service from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"
)

// Config holds the service settings.
type Config struct {
	// Addr is the TCP address the HTTP server listens on, e.g. ":8090".
	Addr string
	// Env is the deployment environment: "development" or "production".
	Env string
	// ShutdownTimeout bounds graceful shutdown of in-flight requests.
	ShutdownTimeout time.Duration
	// DatabaseURL is the PostgreSQL connection string of the service's own database.
	DatabaseURL string
	// RedisURL is the Redis connection string.
	RedisURL string
}

// Logger returns a logger with a format that fits the environment.
func (c Config) Logger() *slog.Logger {
	if c.Env == "production" {
		return slog.New(slog.NewJSONHandler(os.Stdout, nil))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// Load reads the configuration from the environment and applies defaults.
func Load() (Config, error) {
	cfg := Config{
		Addr:            getEnv("MODERATION_ADDR", ":8090"),
		Env:             getEnv("APP_ENV", "development"),
		ShutdownTimeout: 10 * time.Second,
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		RedisURL:        os.Getenv("REDIS_URL"),
	}

	if raw := os.Getenv("MODERATION_SHUTDOWN_TIMEOUT_SECONDS"); raw != "" {
		secs, err := strconv.Atoi(raw)
		if err != nil || secs <= 0 {
			return Config{}, fmt.Errorf("MODERATION_SHUTDOWN_TIMEOUT_SECONDS must be a positive integer, got %q", raw)
		}
		cfg.ShutdownTimeout = time.Duration(secs) * time.Second
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is not set")
	}
	if cfg.RedisURL == "" {
		return Config{}, fmt.Errorf("REDIS_URL is not set")
	}
	if cfg.Env != "development" && cfg.Env != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be development or production, got %q", cfg.Env)
	}
	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
