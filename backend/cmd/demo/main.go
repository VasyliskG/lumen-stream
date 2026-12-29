// Command demo fills an empty platform with believable data for development,
// screenshots and presentations.
//
// It works through the HTTP API like ordinary users, so the videos are really
// converted and moderated. Only the roles are given directly in the database,
// the same way as "api grant-role". A repeated run adds only what is missing.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/VasyliskG/lumen-stream/backend/internal/config"
	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/identity"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	password := os.Getenv("DEMO_PASSWORD")
	if err := checkSettings(cfg, password); err != nil {
		return err
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("FFmpeg is needed to cut the videos: %w", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cache, err := cacheDir()
	if err != nil {
		return err
	}
	unlock, err := lock(cache)
	if err != nil {
		return err
	}
	defer unlock()
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	s := &seeder{
		apiURL:   os.Getenv("DEMO_API_URL"),
		password: password,
		films:    &library{dir: cache, pause: downloadPause, logger: cfg.Logger()},
		roles:    identity.NewService(pool, false),
		logger:   cfg.Logger(),
		users:    map[string]*account{},
		videoIDs: map[string]string{},
	}
	if s.apiURL == "" {
		s.apiURL = "http://localhost:8080"
	}
	if s.rules, err = newClient(cfg.ModerationURL, cfg.ModerationAPIKey, s.logger); err != nil {
		return fmt.Errorf("MODERATION_URL: %w", err)
	}
	return s.run(ctx)
}

// checkSettings refuses to start when the result would be wrong or dangerous.
func checkSettings(cfg config.Config, password string) error {
	if cfg.Production() {
		return errors.New("APP_ENV is production: demo accounts and videos must not get there")
	}
	if password == "" {
		return errors.New("DEMO_PASSWORD is not set: choose a password for the demo accounts")
	}
	if cfg.ModerationURL == "" {
		return errors.New("MODERATION_URL is not set: without the moderation service no video is published. " +
			"Create a client with the scopes check,review,configure, put MODERATION_URL and MODERATION_API_KEY " +
			"into .env and restart the platform (see \"Demo data\" in README.md)")
	}
	return nil
}

func cacheDir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "lumen-stream-demo")
	return dir, os.MkdirAll(dir, 0o750)
}

// lock keeps a second copy of the command away: together they would add
// everything twice. The system removes the lock when the process ends.
func lock(dir string) (unlock func(), err error) {
	file, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // our own folder
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil { //nolint:gosec // a descriptor fits into int
		_ = file.Close()
		return nil, fmt.Errorf("another demo command is running: %w", err)
	}
	return func() { _ = file.Close() }, nil
}
