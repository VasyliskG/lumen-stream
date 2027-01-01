package main

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

func TestRemoveLeavesRealData(t *testing.T) {
	pool := testenv.Database(t)
	addPerson(t, pool, "demo-olena")
	addPerson(t, pool, "demo-ivan")
	addPerson(t, pool, "real")
	// Everybody likes and comments every video; the real user answers under the own one.
	for _, query := range []string{
		`INSERT INTO likes (user_id, video_id) SELECT u.id, v.id FROM users u, videos v`,
		`UPDATE videos SET like_count = 3`,
		`INSERT INTO comments (video_id, author_id, body, status) SELECT v.id, u.id, u.display_name, 'published' FROM users u, videos v`,
	} {
		execute(t, pool, query)
	}
	execute(t, pool, `INSERT INTO comments (video_id, author_id, body, status, parent_id)
		SELECT c.video_id, real.id, 'answer', 'published', c.id FROM comments c, users real
		WHERE c.body = 'demo-ivan' AND c.video_id = (SELECT id FROM videos WHERE title = 'real') AND real.display_name = 'real'`)

	for range 2 { // the second run finds nothing more
		if err := remove(t.Context(), pool, quiet); err != nil {
			t.Fatal(err)
		}
	}
	checks := []struct {
		name, query string
		want        int
	}{
		{"demo-ivan stays because of the answer", "SELECT count(*) FROM users WHERE display_name = 'demo-ivan'", 1},
		{"demo-olena is gone", "SELECT count(*) FROM users WHERE display_name = 'demo-olena'", 0},
		{"the real user stays", "SELECT count(*) FROM users WHERE display_name = 'real'", 1},
		{"only the real video is left", "SELECT count(*) FROM videos", 1},
		{"its likes are counted again", "SELECT like_count FROM videos WHERE title = 'real'", 2},
		{"as many as there are", "SELECT count(*) FROM likes", 2},
		{"the answer stays", "SELECT count(*) FROM comments WHERE body = 'answer'", 1},
		{"the worker deletes the files", "SELECT count(*) FROM outbox_events WHERE topic = 'video.deleted'", 2},
	}
	for _, c := range checks {
		var got int
		if err := pool.QueryRow(t.Context(), c.query).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

// addPerson adds a user with a channel and a published video.
func addPerson(t *testing.T, pool *pgxpool.Pool, name string) {
	t.Helper()
	execute(t, pool, fmt.Sprintf(`
		WITH u AS (INSERT INTO users (email, password_hash, display_name) VALUES ('%[1]s@example.com', '', '%[1]s') RETURNING id),
		     c AS (INSERT INTO channels (owner_id, handle, title) SELECT id, '%[1]s', '%[1]s' FROM u RETURNING id)
		INSERT INTO videos (channel_id, category_id, title, status, duration_ms, published_at)
		SELECT c.id, (SELECT min(id) FROM categories), '%[1]s', 'published', 1000, now() FROM c`, name))
}

func execute(t *testing.T, pool *pgxpool.Pool, query string) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), query); err != nil {
		t.Fatal(err)
	}
}
