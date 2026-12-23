// Package config loads the API server settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds the API server settings.
type Config struct {
	// Addr is the TCP address the HTTP server listens on, e.g. ":8080".
	Addr string
	// Env is the deployment environment: "development" or "production".
	Env string
	// ShutdownTimeout bounds graceful shutdown of in-flight requests.
	ShutdownTimeout time.Duration
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// RedisURL is the Redis connection string.
	RedisURL string
	// TrustedProxies is the number of reverse proxies in front of the server.
	// It tells which X-Forwarded-For entry holds the client address.
	TrustedProxies int
}

// Production reports whether the server runs for real users.
func (c Config) Production() bool {
	return c.Env == "production"
}

// Load reads the configuration from the environment and applies defaults.
func Load() (Config, error) {
	cfg := Config{
		Addr:            getEnv("API_ADDR", ":8080"),
		Env:             getEnv("APP_ENV", "development"),
		ShutdownTimeout: 10 * time.Second,
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		RedisURL:        os.Getenv("REDIS_URL"),
	}

	if raw, ok := os.LookupEnv("API_SHUTDOWN_TIMEOUT_SECONDS"); ok {
		secs, err := strconv.Atoi(raw)
		if err != nil || secs <= 0 {
			return Config{}, fmt.Errorf("API_SHUTDOWN_TIMEOUT_SECONDS must be a positive integer, got %q", raw)
		}
		cfg.ShutdownTimeout = time.Duration(secs) * time.Second
	}

	if raw := os.Getenv("API_TRUSTED_PROXIES"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return Config{}, fmt.Errorf("API_TRUSTED_PROXIES must be zero or a positive integer, got %q", raw)
		}
		cfg.TrustedProxies = n
	}

	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is not set")
	}
	if cfg.RedisURL == "" {
		return Config{}, errors.New("REDIS_URL is not set")
	}

	switch cfg.Env {
	case "development", "production":
	default:
		return Config{}, fmt.Errorf("APP_ENV must be development or production, got %q", cfg.Env)
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
