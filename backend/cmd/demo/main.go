// Command demo fills an empty platform with believable data for development,
// screenshots and presentations.
//
// It works through the HTTP API like ordinary users, so the videos are really
// converted and moderated. Only the roles are given directly in the database,
// the same way as "api grant-role". A repeated run adds only what is missing.
//
// "demo remove" deletes the demo accounts with everything they have made.
//
// On a site with real users both need DEMO_ALLOW_PRODUCTION=yes, and no moderator,
// administrator or moderation rule is added there.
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
	"unicode/utf8"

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
	isRemoval := len(os.Args) == 2 && os.Args[1] == "remove"
	if len(os.Args) > 1 && !isRemoval {
		return errors.New("usage: demo [remove]")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if err := checkPermission(cfg, os.Getenv("DEMO_ALLOW_PRODUCTION")); err != nil {
		return err
	}
	if isRemoval {
		return runRemoval(cfg)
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
		catalog:  fullCatalog(),
		films:    &library{dir: cache, pause: downloadPause, logger: cfg.Logger()},
		roles:    identity.NewService(pool, false),
		logger:   cfg.Logger(),
		users:    map[string]*account{},
		videoIDs: map[string]string{},
		public:   map[string]bool{},
	}
	if s.apiURL == "" {
		s.apiURL = "http://localhost:8080"
	}
	if cfg.Production() {
		s.catalog = publicCatalog()
		// The command runs next to the site, and the public address may lead through a
		// gateway that counts the traffic or asks for a code.
		s.uploadURL = s.apiURL
		return s.run(ctx)
	}
	if s.rules, err = newClient(cfg.ModerationURL, cfg.ModerationAPIKey, s.logger); err != nil {
		return fmt.Errorf("MODERATION_URL: %w", err)
	}
	return s.run(ctx)
}

// minPublicPassword is for accounts whose addresses are in the repository, on a site
// that anyone can open.
const minPublicPassword = 20

func checkPermission(cfg config.Config, allowed string) error {
	if cfg.Production() && allowed != "yes" {
		return errors.New("APP_ENV is production: demo data must not get among real users by accident. " +
			"If you want this, set DEMO_ALLOW_PRODUCTION=yes")
	}
	return nil
}

// checkSettings refuses to start when the result would be wrong or dangerous.
func checkSettings(cfg config.Config, password string) error {
	if password == "" {
		return errors.New("DEMO_PASSWORD is not set: choose a password for the demo accounts")
	}
	if cfg.Production() {
		if utf8.RuneCountInString(password) < minPublicPassword {
			return fmt.Errorf("DEMO_PASSWORD needs at least %d characters with APP_ENV=production", minPublicPassword)
		}
		return nil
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
