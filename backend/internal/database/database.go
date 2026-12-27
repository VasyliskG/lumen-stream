// Package database opens the PostgreSQL pool and applies the migrations.
package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/VasyliskG/lumen-stream/backend/migrations"
)

const (
	startTimeout = 15 * time.Second
	startPause   = 250 * time.Millisecond
	// The code of PostgreSQL for "the database system is starting up".
	stillStarting = "57P03"
)

// Open connects to PostgreSQL and waits until it answers.
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := waitUntilReady(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return pool, nil
}

// waitUntilReady gives the server a few seconds: after a restart it may start later
// than its clients, and in Kubernetes a new pod is let through the network policies
// only a moment after its start. A refusal, such as a wrong password, is final.
func waitUntilReady(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	for {
		err := pool.Ping(ctx)
		var refusal *pgconn.PgError
		if err == nil || (errors.As(err, &refusal) && refusal.Code != stillStarting) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(startPause):
		}
	}
}

// Migrate applies pending migrations. An advisory lock keeps processes that
// start at the same time from applying the same migration twice.
func Migrate(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("load migrations: %w", err)
	}
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	for _, r := range results {
		logger.Info("migration applied", "file", r.Source.Path, "duration", r.Duration)
	}
	return nil
}
