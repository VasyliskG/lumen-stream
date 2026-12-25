// Command reviews is a small site with reviews of a coffee shop. It shows how an
// application that has nothing in common with lumen-stream uses its moderation service:
// everything it knows about the service is in api/moderation.yaml.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const minPasswordLength = 10

type config struct {
	addr, dataDir, moderationURL, moderationKey, ownerPassword string
}

func main() {
	if err := run(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func readConfig() (config, error) {
	c := config{
		addr:          envOr("REVIEWS_ADDR", "127.0.0.1:8070"),
		dataDir:       envOr("REVIEWS_DATA_DIR", "data"),
		moderationURL: envOr("REVIEWS_MODERATION_URL", "http://localhost:8090"),
		moderationKey: os.Getenv("REVIEWS_MODERATION_KEY"),
		ownerPassword: os.Getenv("REVIEWS_OWNER_PASSWORD"),
	}
	address, err := url.Parse(c.moderationURL)
	if err != nil || address.Host == "" || (address.Scheme != "http" && address.Scheme != "https") {
		return c, errors.New("REVIEWS_MODERATION_URL must be an http or https address")
	}
	if c.moderationKey == "" {
		return c, errors.New("REVIEWS_MODERATION_KEY is required")
	}
	if utf8.RuneCountInString(c.ownerPassword) < minPasswordLength {
		return c, fmt.Errorf("REVIEWS_OWNER_PASSWORD must have at least %d characters", minPasswordLength)
	}
	return c, nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func run() error {
	c, err := readConfig()
	if err != nil {
		return err
	}
	store, err := OpenStore(c.dataDir)
	if err != nil {
		return err
	}
	defer func() { _ = store.Close() }()

	moderation := NewModeration(c.moderationURL, c.moderationKey)
	checker := NewChecker(store, moderation)
	handler, err := NewServer(store, moderation, checker, c.ownerPassword)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              c.addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       time.Minute,
		WriteTimeout:      time.Minute,
		IdleTimeout:       time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var background sync.WaitGroup
	background.Go(func() { checker.Run(ctx) })
	defer background.Wait()
	defer stop() // before Wait, also when the server cannot start

	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	slog.Info("listening", "address", c.addr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return server.Shutdown(shutdown)
}
