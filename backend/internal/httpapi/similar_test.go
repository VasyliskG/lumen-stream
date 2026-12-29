package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/recommendation"
	"github.com/VasyliskG/lumen-stream/backend/internal/video"
)

func (a *testApp) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (a *testApp) updateSimilar(t *testing.T) {
	t.Helper()
	if err := recommendation.NewUpdater(a.pool, a.logger).Update(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// similar returns the titles of the list.
func (c *client) similar(id uuid.UUID) []string {
	c.t.Helper()
	var cards []videoCardBody
	c.want(http.StatusOK, "GET", "/videos/"+id.String()+"/similar", nil, &cards)
	found := []string{}
	for _, card := range cards {
		found = append(found, card.Title)
	}
	return found
}

func TestSimilarVideos(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	guest := app.client(t)
	first := app.categoryID(t)
	now := time.Now().UTC()
	add := func(title string, category int16, views int64, tags ...string) uuid.UUID {
		return app.publish(t, author, published{title: title, category: category, tags: tags, views: views, at: now})
	}
	main := add("Головне", first, 0, "гори", "зима")
	liked := add("Подобається тим самим", first+1, 1)
	planned := add("У плейлистах", first+1, 1)
	watched := add("Переглянуте", first+1, 1)
	skipped := add("Кинуте на половині", first+1, 0)
	add("Той самий тег", first+1, 0, "гори")
	add("Та сама категорія", first, 0)
	add("Популярне", first+1, 900)
	hidden := app.newVideo(t, author).ID

	// Before the first update tags, the category and views decide.
	if got, want := guest.similar(main)[:3], []string{"Той самий тег", "Та сама категорія", "Популярне"}; !slices.Equal(got, want) {
		t.Errorf("before the update: %q, want %q", got, want)
	}

	for i := range 6 {
		viewer := app.client(t).register(newEmail())
		app.exec(t, "INSERT INTO likes (user_id, video_id) VALUES ($1, $2), ($1, $3), ($1, $4)", viewer.ID, main, liked, hidden)
		app.exec(t, `INSERT INTO watch_progress (user_id, video_id, position_ms, is_finished)
			VALUES ($1, $2, 501, false), ($1, $3, 500, false), ($1, $4, 0, true)`, viewer.ID, watched, skipped, liked)
		if i < 4 {
			app.exec(t, `WITH p AS (INSERT INTO playlists (owner_id, title) VALUES ($1, 'Мій') RETURNING id)
				INSERT INTO playlist_items (playlist_id, video_id, position) SELECT id, $2, 0 FROM p`, viewer.ID, planned)
		}
	}
	app.updateSimilar(t)

	score := func(other uuid.UUID) (value float32) {
		t.Helper()
		err := app.pool.QueryRow(t.Context(),
			"SELECT score FROM video_similarities WHERE video_id = $1 AND similar_id = $2", main, other).Scan(&value)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatal(err)
		}
		return value
	}
	if score(liked) == 0 || score(liked) != score(watched) {
		t.Errorf("a like with a view gives %v, a view alone %v, want one vote for both", score(liked), score(watched))
	}
	if score(planned) == 0 || score(planned) >= score(liked) {
		t.Errorf("four of six viewers give %v, all six give %v", score(planned), score(liked))
	}
	if score(skipped) != 0 || score(hidden) != 0 {
		t.Errorf("a view of a half gives %v, a hidden video %v, want nothing", score(skipped), score(hidden))
	}

	got := guest.similar(main)
	if len(got) != 7 || slices.Contains(got, "Головне") || slices.Contains(got, "Відео") {
		t.Fatalf("similar = %q, want the other 7 published videos", got)
	}
	for _, title := range []string{"Подобається тим самим", "Переглянуте", "У плейлистах"} {
		if slices.Index(got, title) > slices.Index(got, "Популярне") {
			t.Errorf("%q is after a popular video: %q", title, got)
		}
	}

	// A video that is hidden later disappears at once.
	app.setStatus(t, liked, video.StatusRejected)
	if got := guest.similar(main); len(got) != 6 || slices.Contains(got, "Подобається тим самим") {
		t.Errorf("after a rejection: %q", got)
	}
}

func TestSimilarVideosAccess(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	stranger, _ := app.author(t)
	guest := app.client(t)
	var ids []uuid.UUID
	for i := range 15 {
		ids = append(ids, app.publish(t, author, published{
			title: fmt.Sprint("Відео ", i), category: app.categoryID(t), at: time.Now().UTC()}))
	}
	app.updateSimilar(t)
	path := "/videos/" + ids[0].String() + "/similar"

	var cards []map[string]json.RawMessage
	guest.want(http.StatusOK, "GET", path, nil, &cards)
	if len(cards) != 12 {
		t.Fatalf("%d videos, want 12", len(cards))
	}
	// Scores or numbers of common viewers would tell what other people watch.
	for field := range cards[0] {
		if !slices.Contains([]string{"id", "title", "channel", "thumbnailUrl", "durationMs", "isShort", "viewCount", "publishedAt"}, field) {
			t.Errorf("unexpected field %q", field)
		}
	}

	app.setStatus(t, ids[0], video.StatusReview)
	author.want(http.StatusOK, "GET", path, nil, nil)
	stranger.want(http.StatusNotFound, "GET", path, nil, nil)
	guest.want(http.StatusNotFound, "GET", path, nil, nil)
	guest.want(http.StatusNotFound, "GET", "/videos/"+uuid.NewString()+"/similar", nil, nil)
	guest.want(http.StatusNotFound, "GET", "/videos/x/similar", nil, nil)
}

func TestSimilarVideosUpdate(t *testing.T) {
	app := newTestApp(t)
	author, _ := app.author(t)
	var ids []uuid.UUID
	for range 3 {
		ids = append(ids, app.publish(t, author, published{title: "Відео", category: app.categoryID(t), at: time.Now().UTC()}))
	}
	count := func() (n int) {
		t.Helper()
		if err := app.pool.QueryRow(t.Context(), "SELECT count(*) FROM video_similarities").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Another worker is counting: this one leaves and does not wait.
	other, err := app.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Exec(t.Context(), "SELECT pg_advisory_xact_lock(hashtext('recommendation.similarities'))"); err != nil {
		t.Fatal(err)
	}
	app.updateSimilar(t)
	if n := count(); n != 0 {
		t.Fatalf("%d pairs while another worker has the lock", n)
	}
	if err := other.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	app.updateSimilar(t)
	if n := count(); n != 6 {
		t.Fatalf("%d pairs, want 6", n)
	}

	// An author deletes a video during the updates. Nobody may get an error, and
	// readers may never see an empty table.
	done := make(chan error, 1)
	go func() {
		updater := recommendation.NewUpdater(app.pool, app.logger)
		for range 20 {
			if err := updater.Update(t.Context()); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	deletion, err := app.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deletion.Exec(t.Context(), "SELECT id FROM videos WHERE id = $1 FOR UPDATE", ids[2]); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond) // the update now waits for this video
	if _, err := deletion.Exec(t.Context(), "DELETE FROM videos WHERE id = $1", ids[2]); err != nil {
		t.Fatal(err)
	}
	if err := deletion.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	for finished := false; !finished; {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			finished = true
		default:
			if count() == 0 {
				t.Fatal("a reader saw an empty table")
			}
		}
	}
	if n := count(); n != 2 {
		t.Errorf("%d pairs after the deletion, want 2", n)
	}
}
