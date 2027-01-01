// Command worker runs the background jobs of the platform: it delivers events
// from the database to Redis Streams, repeats the lost ones, converts videos
// and the images of posts, sends them, the comments and the names to moderation, notifies
// users, counts similar videos and removes the files of deleted videos and posts.
//
//	worker healthcheck     check that the running worker is alive (container probe)
//	worker measure-videos  store the size of the videos processed before it was kept
//	worker repack-videos   move the videos in MPEG-TS to the smaller format without encoding them
//	worker subtitle-videos make subtitles for the videos processed before the platform had them
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/config"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/letter"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/monitor"
	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/stream"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// A failed check is repeated every minute. The default number of tries ends in
// less than two hours, and after that the content would stay hidden for good, so
// checks survive an outage of a week.
const checkDeliveries = 7 * 24 * 60

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "worker:", err)
		os.Exit(1)
	}
}

func dispatch(args []string) error {
	switch {
	case len(args) == 0:
		return run()
	case args[0] == "healthcheck" && len(args) == 1:
		return healthcheck(aliveFile(), time.Now())
	case args[0] == "measure-videos" && len(args) == 1:
		return measureVideos()
	case args[0] == "repack-videos" && len(args) == 1:
		return repackVideos()
	case args[0] == "subtitle-videos" && len(args) == 1:
		return subtitleVideos()
	default:
		return errors.New("usage: worker [healthcheck | measure-videos | repack-videos | subtitle-videos]")
	}
}

func measureVideos() error {
	return withStorage(func(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, files *storage.Storage) error {
		return video.NewProcessor(pool, files, cfg.Logger()).MeasureOld(ctx)
	})
}

func repackVideos() error {
	return withStorage(func(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, files *storage.Storage) error {
		return video.NewProcessor(pool, files, cfg.Logger()).RepackOld(ctx)
	})
}

func subtitleVideos() error {
	return withStorage(func(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, files *storage.Storage) error {
		if cfg.ModerationURL == "" {
			return errors.New("MODERATION_URL is not set, and the moderation service recognizes the speech")
		}
		client, err := moderation.NewClient(cfg.ModerationURL, cfg.ModerationAPIKey)
		if err != nil {
			return err
		}
		return moderation.NewChecker(pool, files, client, cfg.Logger()).SubtitleOld(ctx)
	})
}

// withStorage runs a command that needs only the database and the files.
func withStorage(command func(context.Context, config.Config, *pgxpool.Pool, *storage.Storage) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	files, err := storage.New(cfg.Storage)
	if err != nil {
		return err
	}
	return command(ctx, cfg, pool, files)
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
	if cfg.PrepareOnStart {
		if err := database.Migrate(ctx, pool, logger); err != nil {
			return err
		}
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
	posts := post.NewProcessor(pool, files, logger)
	name := uuid.NewString()
	streams := []string{outbox.LetterQueued.Stream()} // the api reads this one
	consumer := func(topic outbox.Topic, group string, handler stream.Handler) *stream.Consumer {
		streams = append(streams, topic.Stream())
		return &stream.Consumer{Redis: rdb, Logger: logger, Stream: topic.Stream(), Group: group, Name: name, Handler: handler}
	}

	notifier := notification.NewNotifier(pool, notification.NewSignals(rdb), logger)

	// One conversion at a time already uses all processor cores.
	jobs := []func(context.Context){
		outbox.NewRelay(pool, rdb, logger).Run,
		consumer(outbox.VideoUploaded, video.Group, processor.HandleUploaded).Run,
		consumer(outbox.VideoDeleted, "file-cleanup", processor.HandleDeleted).Run,
		consumer(outbox.PostSubmitted, post.GroupImages, posts.HandleSubmitted).Run,
		consumer(outbox.PostChecked, post.GroupCleanup, posts.HandleChecked).Run,
		consumer(outbox.PostImagesRemoved, post.GroupCleanup, posts.HandleImagesRemoved).Run,
		consumer(outbox.VideoStatusChanged, "notifications", notifier.HandleVideoStatus).Run,
		consumer(outbox.CommentChecked, "notifications", notifier.HandleComment).Run,
		consumer(outbox.PostChecked, "notifications", notifier.HandlePost).Run,
		consumer(outbox.ChannelRejected, "notifications", notifier.HandleChannelRejected).Run,
		consumer(outbox.PlaylistRejected, "notifications", notifier.HandlePlaylistRejected).Run,
		consumer(outbox.AppealDecided, "notifications", notifier.HandleAppeal).Run,
		notifier.RunCleaner,
		recommendation.NewUpdater(pool, logger).Run,
		func(ctx context.Context) { stayAlive(ctx, aliveFile(), alivePeriod, logger) },
	}
	sources := []outbox.Source{video.Source(), post.Source(), letter.Source()}
	if cfg.ModerationURL == "" {
		// Nobody reads the events, so they wait in the streams until the service is configured.
		logger.Warn("MODERATION_URL is not set: new videos, posts, comments and names wait for moderation and are not published")
	} else {
		client, err := moderation.NewClient(cfg.ModerationURL, cfg.ModerationAPIKey)
		if err != nil {
			return err
		}
		checker := moderation.NewChecker(pool, files, client, logger)
		for topic, handler := range map[outbox.Topic]stream.Handler{
			outbox.VideoProcessed:     checker.HandleVideo,
			outbox.VideoTextChanged:   checker.HandleVideo,
			outbox.VideoAudioQueued:   checker.HandleVideoAudio,
			outbox.CommentSubmitted:   checker.HandleComment,
			outbox.ChannelSubmitted:   checker.HandleChannel,
			outbox.PlaylistSubmitted:  checker.HandlePlaylist,
			outbox.SubtitlesSubmitted: checker.HandleSubtitles,
			outbox.PostReady:          checker.HandlePost,
		} {
			c := consumer(topic, moderation.Group, handler)
			c.Deliveries = checkDeliveries
			jobs = append(jobs, c.Run)
		}
		sources = append(sources, moderation.Sources()...)
	}
	jobs = append(jobs, outbox.NewRecovery(pool, rdb, logger, sources...).Run)
	jobs = append(jobs, func(ctx context.Context) {
		monitor.Serve(ctx, cfg.MetricsAddr, logger, monitor.Queues(pool, rdb, streams))
	})
	logger.Info("worker started", "name", name)
	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Go(func() { job(ctx) })
	}
	wg.Wait()
	logger.Info("worker stopped")
	return nil
}
