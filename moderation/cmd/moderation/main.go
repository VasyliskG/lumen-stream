// Command moderation runs the content moderation service.
//
// Without arguments it creates the database if needed, applies pending
// migrations and starts the server. With PREPARE_ON_START=false it only starts
// the server.
//
//	moderation prepare                               create the database and the bucket, apply migrations
//	moderation healthcheck                            probe the running server (container health check)
//	moderation create-client <name> --scopes <list>   register a client and print its first key
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/moderation/internal/analysis"
	"github.com/VasyliskG/lumen-stream/moderation/internal/check"
	"github.com/VasyliskG/lumen-stream/moderation/internal/client"
	"github.com/VasyliskG/lumen-stream/moderation/internal/config"
	"github.com/VasyliskG/lumen-stream/moderation/internal/database"
	"github.com/VasyliskG/lumen-stream/moderation/internal/httpapi"
	"github.com/VasyliskG/lumen-stream/moderation/internal/monitor"
	"github.com/VasyliskG/lumen-stream/moderation/internal/nsfw"
	"github.com/VasyliskG/lumen-stream/moderation/internal/onnx"
	"github.com/VasyliskG/lumen-stream/moderation/internal/policy"
	"github.com/VasyliskG/lumen-stream/moderation/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/moderation/internal/speech"
	"github.com/VasyliskG/lumen-stream/moderation/internal/storage"
	"github.com/VasyliskG/lumen-stream/moderation/internal/toxicity"
	"github.com/VasyliskG/lumen-stream/moderation/internal/validation"
)

const usage = "usage: moderation [prepare | healthcheck | create-client <name> --scopes check,review,configure,admin [--requests-per-minute 60]]"

const (
	// analysisTimeout leaves time to store the result before clients give up
	// after about a minute.
	analysisTimeout     = 30 * time.Second
	storageStartTimeout = 30 * time.Second
)

// Set at build time with -ldflags "-X main.version=... -X main.commit=...".
var (
	version = "dev"
	commit  = "none"
)

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "moderation:", err)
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
	case args[0] == "create-client" && len(args) > 1:
		name, scopes, perMinute, err := parseCreateClient(args[1:])
		if err != nil {
			return err
		}
		return createClient(ctx, cfg, name, scopes, perMinute)
	default:
		return errors.New(usage)
	}
}

func serve(ctx context.Context, cfg config.Config) error {
	logger := cfg.Logger()
	slog.SetDefault(logger)

	// The models come first: a wrong file must stop the start at once.
	dispatcher, err := loadModels(cfg, logger)
	if err != nil {
		return err
	}

	pool, err := openDatabase(ctx, cfg, logger)
	if err != nil {
		return err
	}
	defer pool.Close()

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
	if cfg.PrepareOnStart {
		if err := waitForBucket(ctx, files, logger); err != nil {
			return err
		}
	}
	if cfg.SkipImages {
		logger.Warn("MODERATION_SKIP_IMAGES is on: images pass without a check")
	}
	if cfg.SkipAudio {
		logger.Warn("MODERATION_SKIP_AUDIO is on: sound passes without a check")
	}
	settings := policy.NewService(pool)
	go monitor.Serve(ctx, cfg.MetricsAddr, logger)

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", cfg.Addr)
	if err != nil {
		return err
	}
	logger.Info("moderation server listening", "addr", cfg.Addr, "env", cfg.Env, "version", version, "commit", commit)
	return run(ctx, listener, httpapi.NewRouter(httpapi.Deps{
		Logger:  logger,
		Clients: client.NewService(pool),
		Policy:  settings,
		Checks: check.NewService(check.Deps{
			Pool:       pool,
			Files:      files,
			Policy:     settings,
			Dispatcher: dispatcher,
			SkipImages: cfg.SkipImages,
			SkipAudio:  cfg.SkipAudio,
			Logger:     logger,
		}),
		Limiter: ratelimit.New(rdb),
	}), cfg.ShutdownTimeout)
}

func openDatabase(ctx context.Context, cfg config.Config, logger *slog.Logger) (*pgxpool.Pool, error) {
	if cfg.PrepareOnStart {
		return database.Open(ctx, cfg.DatabaseURL, logger)
	}
	return database.Connect(ctx, cfg.DatabaseURL)
}

// prepare does what has to happen once before new copies of the server start.
func prepare(ctx context.Context, cfg config.Config) error {
	logger := cfg.Logger()
	pool, err := database.Open(ctx, cfg.DatabaseURL, logger)
	if err != nil {
		return err
	}
	pool.Close()
	files, err := storage.New(cfg.Storage)
	if err != nil {
		return err
	}
	if err := waitForBucket(ctx, files, logger); err != nil {
		return err
	}
	logger.Info("the database and the bucket are ready", "version", version)
	return nil
}

// loadModels returns a dispatcher with the analyzers that the settings turn on. New
// analyzers are added here.
func loadModels(cfg config.Config, logger *slog.Logger) (*analysis.Dispatcher, error) {
	var analyzers []analysis.Analyzer
	cores := 0
	report := func(name string, model onnx.Config, started time.Time, memory int64) {
		monitor.ModelMemory(name, memory)
		cores += model.Threads * model.Parallel
		logger.Info("the model is ready", "analyzer", name, "threads", model.Threads,
			"parallel", model.Parallel, "took", time.Since(started))
	}
	add := func(name string, model onnx.Config, load func() (analysis.Analyzer, error)) error {
		started, memory := time.Now(), monitor.Memory()
		analyzer, err := load()
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		analyzers = append(analyzers, analyzer)
		report(analyzer.Name(), model, started, memory)
		return nil
	}

	if cfg.TextModel.Dir == "" {
		logger.Warn("MODERATION_TEXT_MODEL is not set: only the rules check texts")
	} else if err := add("MODERATION_TEXT_MODEL", cfg.TextModel, func() (analysis.Analyzer, error) {
		return toxicity.Load(cfg.TextModel)
	}); err != nil {
		return nil, err
	}
	if cfg.ImageModel.Dir == "" {
		logger.Warn("MODERATION_IMAGE_MODEL is not set: nothing checks images")
	} else if err := add("MODERATION_IMAGE_MODEL", cfg.ImageModel, func() (analysis.Analyzer, error) {
		return nsfw.Load(cfg.ImageModel)
	}); err != nil {
		return nil, err
	}
	var transcriber analysis.Transcriber
	if cfg.SpeechModel.Dir == "" {
		logger.Warn("MODERATION_SPEECH_MODEL is not set: nothing listens to sound")
	} else {
		started, memory := time.Now(), monitor.Memory()
		recognizer, err := speech.Load(cfg.SpeechModel)
		if err != nil {
			return nil, fmt.Errorf("MODERATION_SPEECH_MODEL: %w", err)
		}
		transcriber = recognizer
		report(recognizer.Name(), cfg.SpeechModel, started, memory)
	}
	if available := runtime.GOMAXPROCS(0); cores > available {
		logger.Warn("the models may take more processor cores than there are, so they will slow each other down",
			"models", cores, "available", available)
	}
	dispatcher := analysis.NewDispatcher(analysisTimeout, analyzers...)
	if transcriber != nil {
		dispatcher.WithSpeech(transcriber)
	}
	return dispatcher, nil
}

// waitForBucket creates the bucket. The storage may start later than the
// service, so it gets some time.
func waitForBucket(ctx context.Context, files *storage.Storage, logger *slog.Logger) error {
	ctx, cancel := context.WithTimeout(ctx, storageStartTimeout)
	defer cancel()
	for {
		err := files.EnsureBucket(ctx)
		if err == nil {
			return nil
		}
		logger.Warn("the storage is not ready", "error", err)
		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Second):
		}
	}
}

// run serves requests until ctx is done, then stops accepting new ones and waits
// for those in progress.
func run(ctx context.Context, listener net.Listener, handler http.Handler, shutdownTimeout time.Duration) error {
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(listener) }()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down", "timeout", shutdownTimeout)
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func parseCreateClient(args []string) (name string, scopes []client.Scope, perMinute int, err error) {
	flags := flag.NewFlagSet("create-client", flag.ContinueOnError)
	list := flags.String("scopes", "", "permissions of the key, separated by commas")
	flags.IntVar(&perMinute, "requests-per-minute", 60, "request limit of the client")
	if err := flags.Parse(args[1:]); err != nil {
		return "", nil, 0, err
	}
	if strings.HasPrefix(args[0], "-") || *list == "" || flags.NArg() > 0 {
		return "", nil, 0, errors.New(usage)
	}
	for scope := range strings.SplitSeq(*list, ",") {
		scopes = append(scopes, client.Scope(strings.TrimSpace(scope)))
	}
	return args[0], scopes, perMinute, nil
}

func createClient(ctx context.Context, cfg config.Config, name string, scopes []client.Scope, perMinute int) error {
	if perMinute < 1 || perMinute > 10000 {
		return errors.New("--requests-per-minute must be between 1 and 10000")
	}
	pool, err := openDatabase(ctx, cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		return err
	}
	defer pool.Close()

	created, key, err := client.NewService(pool).CreateWithKey(ctx,
		client.Input{Name: name, RequestsPerMinute: int32(perMinute), IsActive: true}, scopes)
	var invalid *validation.Error
	if errors.As(err, &invalid) {
		field := slices.Sorted(maps.Keys(invalid.Fields))[0]
		return fmt.Errorf("%s %s", field, invalid.Fields[field])
	}
	if err != nil {
		return err
	}
	// Only the key goes to stdout, so a script can store it.
	fmt.Fprintf(os.Stderr, "client %s (%s) created; the key is shown only once:\n", created.Name, created.ID)
	fmt.Println(key)
	return nil
}
