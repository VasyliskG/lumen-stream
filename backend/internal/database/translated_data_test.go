package database_test

import (
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
	"github.com/VasyliskG/lumen-stream/backend/migrations"
)

// The migration must translate what the platform has written and keep the words
// of people, in both directions.
func TestTranslatedDataMigration(t *testing.T) {
	pool := testenv.Database(t)
	ctx := t.Context()
	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 12); err != nil {
		t.Fatal(err)
	}
	const (
		automatic = "Назва порушує правила платформи. Змініть її, і відео перевірять ще раз."
		allowed   = "Порушень не знайдено."
	)
	if _, err := pool.Exec(ctx, `
		UPDATE categories SET name = 'Пісні' WHERE slug = 'music';
		INSERT INTO categories (slug, name) VALUES ('books', 'Книги');
		WITH owner AS (
			INSERT INTO users (email, password_hash, display_name) VALUES ('a@example.com', '-', 'Автор') RETURNING id
		), channel AS (
			INSERT INTO channels (owner_id, handle, title) SELECT id, 'author', 'Канал' FROM owner RETURNING id
		)
		INSERT INTO videos (channel_id, category_id, title)
		SELECT channel.id, (SELECT min(id) FROM categories), 'Відео' FROM channel`); err != nil {
		t.Fatal(err)
	}
	reasons := []string{automatic, automatic + " Дякую", allowed, "Реклама"}
	for i, reason := range reasons {
		if _, err := pool.Exec(ctx, `
			INSERT INTO content_checks (video_id, content_version, status, reason)
			SELECT id, $1, 'rejected', $2 FROM videos`, i+1, reason); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO review_cases (kind, video_id, content_version, status, reason, decided_at)
			SELECT 'appeal', id, $1, 'allowed', $2, now() FROM videos`, i+1, reason); err != nil {
			t.Fatal(err)
		}
	}
	want := func(table string, wanted ...string) {
		t.Helper()
		for i, reason := range wanted {
			var got string
			err := pool.QueryRow(ctx, "SELECT reason FROM "+table+" WHERE content_version = $1", i+1).Scan(&got)
			if err != nil || got != reason {
				t.Errorf("%s %d: reason = %q, %v, want %q", table, i+1, got, err, reason)
			}
		}
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	want("content_checks", "video_title", automatic+" Дякую", "no_violations", "Реклама")
	want("review_cases", automatic, automatic+" Дякую", "no_violations", "Реклама")
	for slug, name := range map[string]string{"travel": "Travel", "music": "", "books": ""} {
		var got string
		err := pool.QueryRow(ctx, "SELECT COALESCE(name_en, '') FROM categories WHERE slug = $1", slug).Scan(&got)
		if err != nil || got != name {
			t.Errorf("%s: name = %q, %v, want %q", slug, got, err, name)
		}
	}

	if _, err := provider.DownTo(ctx, 12); err != nil {
		t.Fatal(err)
	}
	want("content_checks", reasons...)
	want("review_cases", reasons...)
}
