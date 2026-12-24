// Package testenv connects integration tests to PostgreSQL, Redis and S3.
//
// The tests are skipped when TEST_DATABASE_URL, TEST_REDIS_URL or
// TEST_S3_ENDPOINT is not set. In CI all of them must be set, so a missing
// service cannot hide the tests.
package testenv

import (
	"context"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/moderation/internal/database"
	"github.com/VasyliskG/lumen-stream/moderation/internal/storage"
)

// DatabaseURL returns the address of a database that does not exist yet. It is
// dropped after the test.
func DatabaseURL(t *testing.T) string {
	t.Helper()
	adminURL := require(t, "TEST_DATABASE_URL")
	ctx := context.Background()

	admin, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect to TEST_DATABASE_URL: %v", err)
	}
	name := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop test database: %v", err)
		}
		_ = admin.Close(ctx)
	})

	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	u.Path = "/" + name
	return u.String()
}

// Database returns a pool for a new, migrated database that is dropped after
// the test.
func Database(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := database.Open(context.Background(), DatabaseURL(t), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// Redis returns a client for the test server.
func Redis(t *testing.T) *redis.Client {
	t.Helper()
	opts, err := redis.ParseURL(require(t, "TEST_REDIS_URL"))
	if err != nil {
		t.Fatalf("parse TEST_REDIS_URL: %v", err)
	}
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { _ = rdb.Close() })
	return rdb
}

// Storage returns a client for the test storage. The access keys are the ones of
// the local Docker stack unless the environment says otherwise. All tests share
// the bucket, and keys start with the random ID of a client.
func Storage(t *testing.T) *storage.Storage {
	t.Helper()
	endpoint := require(t, "TEST_S3_ENDPOINT")
	files, err := storage.New(storage.Config{
		Endpoint:  endpoint,
		PublicURL: endpoint,
		AccessKey: getEnv("TEST_S3_ACCESS_KEY", "lumen"),
		SecretKey: getEnv("TEST_S3_SECRET_KEY", "lumen-dev-secret"),
		Bucket:    "moderation-test",
		Region:    "us-east-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := files.EnsureBucket(context.Background()); err != nil {
		t.Fatal(err)
	}
	return files
}

func getEnv(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func require(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s must be set in CI", name)
		}
		t.Skipf("%s is not set", name)
	}
	return value
}
