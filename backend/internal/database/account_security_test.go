package database_test

import (
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
	"github.com/VasyliskG/lumen-stream/backend/migrations"
)

// Accounts that are older than the confirmation of emails count as confirmed.
func TestAccountSecurityMigration(t *testing.T) {
	pool := testenv.Database(t)
	ctx := t.Context()
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 17); err != nil {
		t.Fatal(err)
	}
	add := func(email string) {
		t.Helper()
		if _, err := pool.Exec(ctx, `
			WITH added AS (INSERT INTO users (email, password_hash, display_name) VALUES ($1, '-', 'Тест') RETURNING id)
			INSERT INTO sessions (token_hash, user_id, expires_at, created_at)
			SELECT convert_to($1, 'UTF8'), id, now() + interval '1 day', now() - interval '1 day' FROM added`, email); err != nil {
			t.Fatal(err)
		}
	}
	add("old@example.com")
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	add("new@example.com")
	for email, want := range map[string]bool{"old@example.com": true, "new@example.com": false} {
		var isConfirmed bool
		if err := pool.QueryRow(ctx, "SELECT email_confirmed_at IS NOT NULL FROM users WHERE email = $1", email).Scan(&isConfirmed); err != nil {
			t.Fatal(err)
		}
		if isConfirmed != want {
			t.Errorf("%s: confirmed = %v, want %v", email, isConfirmed, want)
		}
	}
	var kept bool
	err = pool.QueryRow(ctx, "SELECT last_active_at = created_at FROM sessions WHERE token_hash = 'old@example.com'").Scan(&kept)
	if err != nil {
		t.Fatal(err)
	}
	if !kept {
		t.Error("an old session looks active now")
	}
}
