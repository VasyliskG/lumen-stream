// Command api runs the lumen-stream HTTP API server.
//
// Without arguments it applies pending migrations and starts the server. With
// PREPARE_ON_START=false it only starts the server.
//
//	api prepare                    apply pending migrations and create the bucket
//	api healthcheck                probe the running server (container health check)
//	api grant-role <email> <role>  give a role, for example to the first administrator
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/audit"
	"github.com/VasyliskG/lumen-stream/backend/internal/catalog"
	"github.com/VasyliskG/lumen-stream/backend/internal/channel"
	"github.com/VasyliskG/lumen-stream/backend/internal/comment"
	"github.com/VasyliskG/lumen-stream/backend/internal/complaint"
	"github.com/VasyliskG/lumen-stream/backend/internal/config"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/history"
	"github.com/VasyliskG/lumen-stream/backend/internal/httpapi"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
	"github.com/VasyliskG/lumen-stream/backend/internal/letter"
	"github.com/VasyliskG/lumen-stream/backend/internal/moderation"
	"github.com/VasyliskG/lumen-stream/backend/internal/monitor"
	"github.com/VasyliskG/lumen-stream/backend/internal/notification"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/playlist"
	"github.com/VasyliskG/lumen-stream/backend/internal/post"
	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
	"github.com/VasyliskG/lumen-stream/backend/internal/social"
	"github.com/VasyliskG/lumen-stream/backend/internal/stats"
	"github.com/VasyliskG/lumen-stream/backend/internal/storage"
	"github.com/VasyliskG/lumen-stream/backend/internal/stream"
	"github.com/VasyliskG/lumen-stream/backend/internal/subtitle"
	"github.com/VasyliskG/lumen-stream/backend/internal/validation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

// Set at build time with -ldflags "-X main.version=... -X main.commit=...".
var (
	version = "dev"
	commit  = "none"
)

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "api:", err)
		os.Exit(1)
	}
}

func dispatch(args []string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch {
	case len(args) == 0:
		return serve(ctx, cfg)
	case args[0] == "prepare" && len(args) == 1:
		return prepare(ctx, cfg)
	case args[0] == "healthcheck" && len(args) == 1:
		return healthcheck(cfg.Addr)
	case args[0] == "grant-role" && len(args) == 3:
		return grantRole(ctx, cfg, args[1], identity.Role(args[2]))
	default:
		return errors.New("usage: api [prepare | healthcheck | grant-role <email> <role>]")
	}
}

func serve(ctx context.Context, cfg config.Config) error {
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
	// Without it a request to a hung Redis ignores the short timeout of the limits.
	redisOptions.ContextTimeoutEnabled = true
	rdb := redis.NewClient(redisOptions)
	defer func() { _ = rdb.Close() }()

	files, err := storage.New(cfg.Storage)
	if err != nil {
		return err
	}

	var moderationClient *moderation.Client
	if cfg.ModerationURL == "" {
		logger.Warn("MODERATION_URL is not set: moderators cannot decide about checks or open the rules")
	} else if moderationClient, err = moderation.NewClient(cfg.ModerationURL, cfg.ModerationAPIKey); err != nil {
		return err
	}

	// The hub ends the open streams when it stops, otherwise the shutdown would
	// wait for them.
	hub := notification.NewHub(rdb, logger)
	go hub.Run(ctx)

	// The letters go from here and not from the worker: the worker opens files from
	// users, so it has neither a way to the internet nor the password of the mail.
	var letters sync.WaitGroup
	defer letters.Wait()
	if cfg.HasMail() {
		sender := letter.NewSender(pool, cfg.Mail, cfg.Storage.PublicURL, logger)
		consumer := &stream.Consumer{
			Redis: rdb, Logger: logger, Stream: outbox.LetterQueued.Stream(), Group: letter.Group, Name: uuid.NewString(),
			Handler: sender.Handle,
		}
		background, stop := context.WithCancel(ctx)
		defer stop() // also when the server does not start
		letters.Go(func() { consumer.Run(background) })
		letters.Go(func() { sender.RunCleaner(background) })
	} else {
		logger.Warn("SMTP_ADDR is not set: nobody has to confirm an email, and a forgotten password cannot be reset")
	}

	go monitor.Serve(ctx, cfg.MetricsAddr, logger, monitor.Ready(pool, rdb))

	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: httpapi.NewRouter(httpapi.Deps{
			Logger:         logger,
			Info:           httpapi.BuildInfo{Version: version, Commit: commit},
			Identity:       identity.NewService(pool, cfg.HasMail()),
			Catalog:        catalog.NewService(pool, files),
			Channels:       channel.NewService(pool),
			Videos:         video.NewService(pool, files),
			Subtitles:      subtitle.NewService(pool),
			Social:         social.NewService(pool),
			Comments:       comment.NewService(pool),
			History:        history.NewService(pool, files),
			Playlists:      playlist.NewService(pool, files),
			Posts:          post.NewService(pool, files),
			Stats:          stats.NewService(pool),
			Recommender:    recommendation.NewService(pool, files, rdb),
			Moderation:     moderation.NewQueue(pool, files, moderationClient, logger),
			Rules:          moderation.NewSettings(pool, moderationClient, logger),
			Clients:        moderation.NewClients(pool, moderationClient, logger),
			Complaints:     complaint.NewService(pool),
			Audit:          audit.NewLog(pool),
			Notifications:  notification.NewService(pool, notification.NewSignals(rdb), logger),
			Hub:            hub,
			Limiter:        ratelimit.New(rdb),
			SecureCookies:  cfg.Production(),
			TrustedProxies: cfg.TrustedProxies,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		// Longer than nginx keeps an idle connection (30 s in default.conf.template).
		// Otherwise a request may come at the moment when the server closes it.
		IdleTimeout: 120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api server listening", "addr", cfg.Addr, "env", cfg.Env, "version", version)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down", "timeout", cfg.ShutdownTimeout)
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.ShutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// prepare does what has to happen once before new copies of the servers start.
func prepare(ctx context.Context, cfg config.Config) error {
	logger := cfg.Logger()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool, logger); err != nil {
		return err
	}
	files, err := storage.New(cfg.Storage)
	if err != nil {
		return err
	}
	if err := files.EnsureBucket(ctx); err != nil {
		return err
	}
	logger.Info("the database and the bucket are ready", "version", version)
	return nil
}

func grantRole(ctx context.Context, cfg config.Config, email string, role identity.Role) error {
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	user, err := identity.NewService(pool, cfg.HasMail()).GrantRole(ctx, email, role)
	var invalid *validation.Error
	if errors.As(err, &invalid) {
		return errors.New(invalid.Fields["roles"])
	}
	if err != nil {
		return err
	}
	fmt.Println(user.Email, user.Roles)
	return nil
}
