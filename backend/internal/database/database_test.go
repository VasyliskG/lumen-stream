package database_test

import (
	"context"
	"log/slog"
	"testing"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

func TestMigrateTwice(t *testing.T) {
	pool := testenv.Database(t) // the first run
	ctx := context.Background()

	if err := database.Migrate(ctx, pool, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("second run: %v", err)
	}
	var categories int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM categories").Scan(&categories); err != nil {
		t.Fatal(err)
	}
	if categories == 0 {
		t.Error("default categories are missing")
	}
}
