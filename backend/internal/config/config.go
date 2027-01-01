// Package config loads the settings of the api and the worker from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/VasyliskG/lumen-stream/backend/internal/letter"
	"github.com/VasyliskG/lumen-stream/backend/internal/logs"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
)

// Config holds the API server settings.
type Config struct {
	// Addr is the TCP address the HTTP server listens on, e.g. ":8080".
	Addr string
	// MetricsAddr is the address for the monitoring system, closed to everybody else. Empty:
	// the numbers are not shown.
	MetricsAddr string
	// LogJSON makes the log readable for programs also outside of production.
	LogJSON bool
	// Env is the deployment environment: "development" or "production".
	Env string
	// ShutdownTimeout bounds graceful shutdown of in-flight requests.
	ShutdownTimeout time.Duration
	// DatabaseURL is the PostgreSQL connection string.
	DatabaseURL string
	// PrepareOnStart makes the process apply the migrations itself. With several
	// copies the command "prepare" does it once before they start.
	PrepareOnStart bool
	// RedisURL is the Redis connection string.
	RedisURL string
	// TrustedProxies is the number of reverse proxies in front of the server.
	// It tells which X-Forwarded-For entry holds the client address.
	TrustedProxies int
	// Storage is the object storage for media files.
	Storage storage.Config
	// ModerationURL is the address of the moderation service. Without it videos
	// wait and are not published, and moderators have no queue.
	ModerationURL string
	// ModerationAPIKey is the key of the platform in the moderation service.
	ModerationAPIKey string
	// Mail is the server for letters. Without its address the platform sends none.
	Mail letter.SMTP
}

// minEdgeKey keeps out keys that can be guessed from a signed link.
const minEdgeKey = 32

// HasMail reports whether the platform can send letters.
func (c Config) HasMail() bool {
	return c.Mail.Addr != ""
}

// Production reports whether the server runs for real users.
func (c Config) Production() bool {
	return c.Env == "production"
}

// Logger returns a logger with a format that fits the environment.
func (c Config) Logger() *slog.Logger {
	if c.Production() || c.LogJSON {
		return slog.New(logs.NewHandler(slog.NewJSONHandler(os.Stdout, nil)))
	}
	return slog.New(logs.NewHandler(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})))
}

// Load reads the configuration from the environment and applies defaults.
func Load() (Config, error) {
	cfg := Config{
		Addr:            getEnv("API_ADDR", ":8080"),
		MetricsAddr:     os.Getenv("METRICS_ADDR"),
		LogJSON:         os.Getenv("LOG_FORMAT") == "json",
		Env:             getEnv("APP_ENV", "development"),
		ShutdownTimeout: 10 * time.Second,
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		PrepareOnStart:  true,
		RedisURL:        os.Getenv("REDIS_URL"),
		Storage: storage.Config{
			Endpoint:     os.Getenv("S3_ENDPOINT"),
			PublicURL:    os.Getenv("S3_PUBLIC_URL"),
			ThumbnailURL: os.Getenv("S3_THUMBNAIL_URL"),
			EdgeKey:      os.Getenv("EDGE_KEY"),
			AccessKey:    os.Getenv("S3_ACCESS_KEY"),
			SecretKey:    os.Getenv("S3_SECRET_KEY"),
			Bucket:       getEnv("S3_BUCKET", "media"),
			Region:       getEnv("S3_REGION", "us-east-1"),
		},
		ModerationURL:    os.Getenv("MODERATION_URL"),
		ModerationAPIKey: os.Getenv("MODERATION_API_KEY"),
	}

	if raw, ok := os.LookupEnv("API_SHUTDOWN_TIMEOUT_SECONDS"); ok {
		secs, err := strconv.Atoi(raw)
		if err != nil || secs <= 0 {
			return Config{}, fmt.Errorf("API_SHUTDOWN_TIMEOUT_SECONDS must be a positive integer, got %q", raw)
		}
		cfg.ShutdownTimeout = time.Duration(secs) * time.Second
	}

	if raw := os.Getenv("PREPARE_ON_START"); raw != "" {
		prepare, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("PREPARE_ON_START must be true or false, got %q", raw)
		}
		cfg.PrepareOnStart = prepare
	}

	if raw := os.Getenv("API_TRUSTED_PROXIES"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			return Config{}, fmt.Errorf("API_TRUSTED_PROXIES must be zero or a positive integer, got %q", raw)
		}
		cfg.TrustedProxies = n
	}

	required := []struct{ name, value string }{
		{"DATABASE_URL", cfg.DatabaseURL},
		{"REDIS_URL", cfg.RedisURL},
		{"S3_ENDPOINT", cfg.Storage.Endpoint},
		{"S3_PUBLIC_URL", cfg.Storage.PublicURL},
		{"S3_ACCESS_KEY", cfg.Storage.AccessKey},
		{"S3_SECRET_KEY", cfg.Storage.SecretKey},
	}
	for _, r := range required {
		if r.value == "" {
			return Config{}, fmt.Errorf("%s is not set", r.name)
		}
	}

	if n := len(cfg.Storage.EdgeKey); n > 0 && n < minEdgeKey {
		return Config{}, fmt.Errorf("EDGE_KEY must have at least %d characters, for example from openssl rand -hex 32", minEdgeKey)
	}

	if cfg.ModerationURL != "" && cfg.ModerationAPIKey == "" {
		return Config{}, errors.New("MODERATION_API_KEY is not set, but MODERATION_URL is")
	}

	mailSettings, err := loadMail(cfg.Production())
	if err != nil {
		return Config{}, err
	}
	cfg.Mail = mailSettings

	switch cfg.Env {
	case "development", "production":
	default:
		return Config{}, fmt.Errorf("APP_ENV must be development or production, got %q", cfg.Env)
	}

	if cfg.Production() {
		if err := rejectExamplePasswords(cfg.DatabaseURL, cfg.Storage.SecretKey); err != nil {
			return Config{}, err
		}
	}

	return cfg, nil
}

func loadMail(isProduction bool) (letter.SMTP, error) {
	addr := os.Getenv("SMTP_ADDR")
	if addr == "" {
		return letter.SMTP{}, nil
	}
	if host, port, err := net.SplitHostPort(addr); err != nil || host == "" || port == "" {
		return letter.SMTP{}, fmt.Errorf("SMTP_ADDR must look like smtp.example.com:587, got %q", addr)
	}
	from, err := mail.ParseAddress(os.Getenv("MAIL_FROM"))
	if err != nil {
		return letter.SMTP{}, errors.New("MAIL_FROM must look like lumen-stream <no-reply@example.com> when SMTP_ADDR is set")
	}
	return letter.SMTP{
		Addr:       addr,
		Username:   os.Getenv("SMTP_USERNAME"),
		Password:   os.Getenv("SMTP_PASSWORD"),
		From:       *from,
		RequireTLS: isProduction,
	}, nil
}

// The passwords of .env.example and compose.yaml are public.
const (
	examplePostgresPassword = "lumen-dev-password" //nolint:gosec // public on purpose, it must be refused
	exampleS3SecretKey      = "lumen-dev-secret"   //nolint:gosec // public on purpose, it must be refused
)

func rejectExamplePasswords(databaseURL, s3SecretKey string) error {
	const advice = "is the public one from .env.example; set your own before you run with APP_ENV=production"
	if strings.Contains(databaseURL, examplePostgresPassword) {
		return errors.New("the password in DATABASE_URL (POSTGRES_PASSWORD) " + advice)
	}
	if s3SecretKey == exampleS3SecretKey {
		return errors.New("S3_SECRET_KEY " + advice)
	}
	return nil
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
