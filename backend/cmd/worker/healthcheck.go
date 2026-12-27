package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

const (
	alivePeriod = 10 * time.Second
	// A conversion takes all processor cores, so a few late marks are normal.
	aliveLimit = time.Minute
)

// aliveFile is where the worker, which has no server, leaves a mark for the probes.
func aliveFile() string {
	return filepath.Join(os.TempDir(), "lumen-worker-alive")
}

// stayAlive renews the mark until the context ends. It does not look at the
// database or Redis: a restart of the worker would not repair them.
func stayAlive(ctx context.Context, path string, period time.Duration, logger *slog.Logger) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			logger.Warn("mark the worker as alive", "error", err)
		}
		select {
		case <-ctx.Done():
			_ = os.Remove(path)
			return
		case <-ticker.C:
		}
	}
}

// healthcheck fails when the mark is missing or old.
func healthcheck(path string, now time.Time) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("the worker has not started: %w", err)
	}
	if age := now.Sub(info.ModTime()); age > aliveLimit {
		return fmt.Errorf("the worker was alive %s ago", age.Round(time.Second))
	}
	return nil
}
