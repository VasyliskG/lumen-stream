package database_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/VasyliskG/lumen-stream/moderation/internal/database"
	"github.com/VasyliskG/lumen-stream/moderation/internal/testenv"
)

// Several copies of the service can start at the same time on a server that has
// no moderation database yet.
func TestOpenCreatesDatabaseOnce(t *testing.T) {
	url := testenv.DatabaseURL(t)
	ctx := context.Background()

	const copies = 4
	errs := make(chan error, copies)
	for range copies {
		go func() {
			pool, err := database.Open(ctx, url, slog.New(slog.DiscardHandler))
			if err == nil {
				pool.Close()
			}
			errs <- err
		}()
	}
	for range copies {
		if err := <-errs; err != nil {
			t.Error(err)
		}
	}

	pool, err := database.Open(ctx, url, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("open an existing database: %v", err)
	}
	defer pool.Close()
	var clients int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM clients").Scan(&clients); err != nil {
		t.Fatal(err)
	}
}

// Copies that do not prepare the database must not create an empty one either.
func TestConnectChangesNothing(t *testing.T) {
	url := testenv.DatabaseURL(t)
	ctx := context.Background()

	if pool, err := database.Connect(ctx, url); err == nil {
		pool.Close()
		t.Fatal("a missing database: error = nil, want an error")
	}
	pool, err := database.Open(ctx, url, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	if pool, err = database.Connect(ctx, url); err != nil {
		t.Fatalf("a prepared database: %v", err)
	}
	pool.Close()
}
