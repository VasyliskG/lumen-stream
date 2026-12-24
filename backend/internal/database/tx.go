package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgreSQL error codes.
const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

// InTx runs fn in a transaction and rolls it back when fn returns an error.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, fn)
}

// UniqueViolation returns the constraint that a duplicate value broke, or "".
func UniqueViolation(err error) string {
	return violated(err, uniqueViolation)
}

// ForeignKeyViolation returns the constraint that a missing row broke, or "".
func ForeignKeyViolation(err error) string {
	return violated(err, foreignKeyViolation)
}

func violated(err error, code string) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == code {
		return pgErr.ConstraintName
	}
	return ""
}
