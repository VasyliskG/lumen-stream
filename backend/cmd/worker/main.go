// Command worker runs the background jobs of the platform: it delivers events
// from the database to Redis Streams, converts videos and removes their files.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/config"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/stream"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger := cfg.Logger()
	slog.SetDefault(logger)

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool, logger); err != nil {
		return err
	}
	redisOptions, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return fmt.Errorf("parse REDIS_URL: %w", err)
	}
	rdb := redis.NewClient(redisOptions)
	defer func() { _ = rdb.Close() }()
	files, err := storage.New(cfg.Storage)
	if err != nil {
		return err
	}

	if err := video.CleanTemp(); err != nil {
		logger.Warn("clean temporary files", "error", err)
	}
	processor := video.NewProcessor(pool, files, logger)
	name := uuid.NewString()
	consumer := func(topic outbox.Topic, group string, handler stream.Handler) func(context.Context) {
		c := &stream.Consumer{Redis: rdb, Logger: logger, Stream: topic.Stream(), Group: group, Name: name, Handler: handler}
		return c.Run
	}

	// One conversion at a time already uses all processor cores.
	jobs := []func(context.Context){
		outbox.NewRelay(pool, rdb, logger).Run,
		consumer(outbox.VideoUploaded, "transcoding", processor.HandleUploaded),
		consumer(outbox.VideoDeleted, "file-cleanup", processor.HandleDeleted),
	}
	logger.Info("worker started", "name", name)
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Go(func() { job(ctx) })
	}
	wg.Wait()
	logger.Info("worker stopped")
	return nil
}
