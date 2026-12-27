// Package database creates, opens and migrates the database of the service.
package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/VasyliskG/lumen-stream/moderation/migrations"
)

// PostgreSQL error codes.
const (
	unknownDatabase     = "3D000"
	duplicateDatabase   = "42P04"
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
	stillStarting       = "57P03"
)

const (
	startTimeout = 15 * time.Second
	startPause   = 250 * time.Millisecond
)

// Connect opens a database that is prepared already and waits until it answers.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := waitUntilReady(ctx, pool.Ping); err != nil {
		pool.Close()
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return pool, nil
}

// waitUntilReady gives the server a few seconds: after a restart it may start later
// than its clients, and in Kubernetes a new pod is let through the network policies
// only a moment after its start. A refusal, such as a wrong password, is final.
func waitUntilReady(ctx context.Context, connect func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	for {
		err := connect(ctx)
		if refusal := code(err); err == nil || (refusal != "" && refusal != stillStarting) {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(startPause):
		}
	}
}

// Open connects to PostgreSQL, creates the database if it is missing and
// applies the migrations.
func Open(ctx context.Context, url string, logger *slog.Logger) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse database URL: %w", err)
	}
	if err := ensureExists(ctx, cfg.ConnConfig, logger); err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := migrate(ctx, pool, logger); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// ensureExists creates the database on the first start. The init scripts of the
// PostgreSQL image run only on an empty volume, so they would miss a server that
// already holds the platform data.
func ensureExists(ctx context.Context, cfg *pgx.ConnConfig, logger *slog.Logger) error {
	err := waitUntilReady(ctx, func(ctx context.Context) error {
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err != nil {
			return err
		}
		return conn.Close(ctx)
	})
	if err == nil {
		return nil
	}
	if code(err) != unknownDatabase {
		return fmt.Errorf("connect to database: %w", err)
	}

	admin := cfg.Copy()
	admin.Database = "postgres"
	conn, err := pgx.ConnectConfig(ctx, admin)
	if err != nil {
		return fmt.Errorf("connect to create the database: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()

	_, err = conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{cfg.Database}.Sanitize())
	switch code(err) {
	case duplicateDatabase, uniqueViolation: // another process was faster
		return nil
	}
	if err != nil {
		return fmt.Errorf("create database: %w", err)
	}
	logger.Info("database created", "name", cfg.Database)
	return nil
}

// migrate applies pending migrations. An advisory lock keeps processes that
// start at the same time from applying the same migration twice.
func migrate(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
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

// InTx runs fn in a transaction and rolls it back when fn returns an error.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, fn)
}

// UniqueViolation reports whether a duplicate value caused the error.
func UniqueViolation(err error) bool {
	return code(err) == uniqueViolation
}

// ForeignKeyViolation reports whether a missing row caused the error.
func ForeignKeyViolation(err error) bool {
	return code(err) == foreignKeyViolation
}

func code(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
