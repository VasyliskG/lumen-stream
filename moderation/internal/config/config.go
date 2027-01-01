// Package config loads the settings of the service from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/VasyliskG/lumen-stream/moderation/internal/logs"
	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
	"github.com/VasyliskG/lumen-stream/moderation/internal/storage"
)

// maxCount catches typing errors in the numbers of threads.
const maxCount = 256

// Config holds the service settings.
type Config struct {
	// Addr is the TCP address the HTTP server listens on, e.g. ":8090".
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
	// DatabaseURL is the PostgreSQL connection string of the service's own database.
	DatabaseURL string
	// PrepareOnStart makes the process create the database and the bucket
	// and apply the migrations itself. With several
	// copies the command "prepare" does it once before they start.
	PrepareOnStart bool
	// RedisURL is the Redis connection string.
	RedisURL string
	// Storage keeps the images that clients send.
	Storage storage.Config
	// SkipImages lets images pass while no analyzer understands them. It is always
	// false with an image model and is not allowed in production.
	SkipImages bool
	// SkipAudio does the same for sound.
	SkipAudio bool
	// TextModel finds toxic texts. Without a directory only the rules check texts.
	TextModel onnx.Config
	// ImageModel finds explicit images. Without a directory images wait for a
	// moderator.
	ImageModel onnx.Config
	// SpeechModel turns sound into text. Without a directory sound waits for a
	// moderator.
	SpeechModel onnx.Config
}

// Logger returns a logger with a format that fits the environment.
func (c Config) Logger() *slog.Logger {
	if c.Env == "production" || c.LogJSON {
		return slog.New(logs.NewHandler(slog.NewJSONHandler(os.Stdout, nil)))
	}
	return slog.New(logs.NewHandler(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug})))
}

// Load reads the configuration from the environment and applies defaults.
func Load() (Config, error) {
	library := getEnv("MODERATION_ONNX_RUNTIME", "/lib/libonnxruntime.so.1.31.0")
	cfg := Config{
		Addr:            getEnv("MODERATION_ADDR", ":8090"),
		MetricsAddr:     os.Getenv("METRICS_ADDR"),
		LogJSON:         os.Getenv("LOG_FORMAT") == "json",
		Env:             getEnv("APP_ENV", "development"),
		ShutdownTimeout: 10 * time.Second,
		DatabaseURL:     os.Getenv("DATABASE_URL"),
		PrepareOnStart:  true,
		RedisURL:        os.Getenv("REDIS_URL"),
		Storage: storage.Config{
			Endpoint:  os.Getenv("S3_ENDPOINT"),
			PublicURL: os.Getenv("S3_PUBLIC_URL"),
			AccessKey: os.Getenv("S3_ACCESS_KEY"),
			SecretKey: os.Getenv("S3_SECRET_KEY"),
			Bucket:    getEnv("S3_BUCKET", "moderation"),
			Region:    getEnv("S3_REGION", "us-east-1"),
		},
		TextModel:  onnx.Config{Dir: os.Getenv("MODERATION_TEXT_MODEL"), Library: library},
		ImageModel: onnx.Config{Dir: os.Getenv("MODERATION_IMAGE_MODEL"), Library: library},
		// It has a library of its own and recognizes one excerpt at a time.
		SpeechModel: onnx.Config{Dir: os.Getenv("MODERATION_SPEECH_MODEL"), Parallel: 1},
	}

	if raw := os.Getenv("MODERATION_SHUTDOWN_TIMEOUT_SECONDS"); raw != "" {
		secs, err := strconv.Atoi(raw)
		if err != nil || secs <= 0 {
			return Config{}, fmt.Errorf("MODERATION_SHUTDOWN_TIMEOUT_SECONDS must be a positive integer, got %q", raw)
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

	for _, skip := range []struct {
		name   string
		model  onnx.Config
		target *bool
	}{
		{"MODERATION_SKIP_IMAGES", cfg.ImageModel, &cfg.SkipImages},
		{"MODERATION_SKIP_AUDIO", cfg.SpeechModel, &cfg.SkipAudio},
	} {
		raw := os.Getenv(skip.name)
		if raw == "" {
			continue
		}
		value, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("%s must be true or false, got %q", skip.name, raw)
		}
		*skip.target = value && skip.model.Dir == ""
	}

	for _, count := range []struct {
		name     string
		fallback int
		target   *int
	}{
		{"MODERATION_TEXT_MODEL_THREADS", 4, &cfg.TextModel.Threads},
		{"MODERATION_TEXT_MODEL_PARALLEL", 1, &cfg.TextModel.Parallel},
		{"MODERATION_IMAGE_MODEL_THREADS", 4, &cfg.ImageModel.Threads},
		{"MODERATION_IMAGE_MODEL_PARALLEL", 1, &cfg.ImageModel.Parallel},
		{"MODERATION_SPEECH_MODEL_THREADS", 4, &cfg.SpeechModel.Threads},
	} {
		n, err := getCount(count.name, count.fallback)
		if err != nil {
			return Config{}, err
		}
		*count.target = n
	}

	for _, required := range []struct{ name, value string }{
		{"DATABASE_URL", cfg.DatabaseURL},
		{"REDIS_URL", cfg.RedisURL},
		{"S3_ENDPOINT", cfg.Storage.Endpoint},
		{"S3_PUBLIC_URL", cfg.Storage.PublicURL},
		{"S3_ACCESS_KEY", cfg.Storage.AccessKey},
		{"S3_SECRET_KEY", cfg.Storage.SecretKey},
	} {
		if required.value == "" {
			return Config{}, fmt.Errorf("%s is not set", required.name)
		}
	}
	if cfg.Env != "development" && cfg.Env != "production" {
		return Config{}, fmt.Errorf("APP_ENV must be development or production, got %q", cfg.Env)
	}
	if cfg.SkipImages && cfg.Env == "production" {
		return Config{}, fmt.Errorf("MODERATION_SKIP_IMAGES is not allowed in production")
	}
	if cfg.SkipAudio && cfg.Env == "production" {
		return Config{}, fmt.Errorf("MODERATION_SKIP_AUDIO is not allowed in production")
	}
	if cfg.Env == "production" {
		if err := rejectExamplePasswords(cfg.DatabaseURL, cfg.Storage.SecretKey); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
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

// getCount reads a number of threads or parallel jobs.
func getCount(key string, fallback int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxCount {
		return 0, fmt.Errorf("%s must be an integer from 1 to %d, got %q", key, maxCount, raw)
	}
	return n, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
