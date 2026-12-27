package main

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHealthcheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alive")
	if err := healthcheck(path, time.Now()); err == nil {
		t.Error("before the start: error = nil, want an error")
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		stayAlive(ctx, path, time.Millisecond, slog.New(slog.DiscardHandler))
	}()
	for deadline := time.Now().Add(5 * time.Second); healthcheck(path, time.Now()) != nil; {
		if time.Now().After(deadline) {
			t.Fatal("the worker did not become healthy")
		}
		time.Sleep(time.Millisecond)
	}
	if err := healthcheck(path, time.Now().Add(2*aliveLimit)); err == nil {
		t.Error("old mark: error = nil, want an error")
	}

	cancel()
	<-done
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("after the stop: %v, want no file", err)
	}
}
