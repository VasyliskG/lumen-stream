package monitor_test

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/monitor"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

var discard = slog.New(slog.DiscardHandler)

func show(t *testing.T, collectors ...monitor.Collector) string {
	t.Helper()
	answer := httptest.NewRecorder()
	monitor.Handler(discard, collectors...).ServeHTTP(answer, httptest.NewRequest("GET", "/metrics", nil))
	return answer.Body.String()
}

func TestHandlerShowsWhatWasCounted(t *testing.T) {
	monitor.Request("GET /api/v1/videos", 200, 20*time.Millisecond, false)
	monitor.Request("GET /api/v1/notifications/stream", 200, time.Hour, true)
	monitor.Event("events:test", "group", monitor.EventDead)
	page := show(t)
	for _, want := range []string{
		`lumen_http_requests_total{route="GET /api/v1/videos",status="200"} 1`,
		`lumen_http_request_duration_seconds_count{route="GET /api/v1/videos"} 1`,
		`lumen_http_requests_total{route="GET /api/v1/notifications/stream",status="200"} 1`,
		`lumen_events_total{stream="events:test",group="group",result="dead"} 1`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("no %s", want)
		}
	}
	if strings.Contains(page, `duration_seconds_count{route="GET /api/v1/notifications/stream"}`) {
		t.Error("an open stream looks like a slow answer")
	}
}

func TestConversionIsShownOnlyWhileItRuns(t *testing.T) {
	id := uuid.New()
	progress := monitor.StartConversion(id)
	progress.Stage("download")
	progress.Stage("convert")
	page := show(t)
	if !strings.Contains(page, `{video="`+id.String()+`",stage="convert"}`) || strings.Contains(page, `stage="download"`) {
		t.Errorf("the page does not show one stage:\n%s", page)
	}
	progress.Done()
	if strings.Contains(show(t), id.String()) {
		t.Error("a finished video is still shown")
	}
}

func TestQueues(t *testing.T) {
	pool, rdb := testenv.Database(t), testenv.Redis(t)
	ctx := context.Background()
	if _, err := pool.Exec(ctx, `
		WITH u AS (INSERT INTO users (email, password_hash, display_name) VALUES ('a@example.com', 'x', 'Author') RETURNING id),
		     c AS (INSERT INTO channels (owner_id, handle, title) SELECT id, 'queue', 'Queue' FROM u RETURNING id)
		INSERT INTO videos (channel_id, category_id, title, status)
		SELECT c.id, 1, 'Video', s FROM c, unnest(ARRAY['uploaded', 'uploaded', 'moderation', 'review']) s`); err != nil {
		t.Fatal(err)
	}
	stream := "events:queues-" + uuid.NewString()
	t.Cleanup(func() { rdb.Del(ctx, stream, stream+":dead") })
	rdb.XGroupCreateMkStream(ctx, stream, "work", "0")
	for range 3 {
		rdb.XAdd(ctx, &redis.XAddArgs{Stream: stream, Values: []any{"payload", "{}"}})
	}
	rdb.XReadGroup(ctx, &redis.XReadGroupArgs{Streams: []string{stream, ">"}, Group: "work", Consumer: "one", Count: 1})
	rdb.XAdd(ctx, &redis.XAddArgs{Stream: stream + ":dead", Values: []any{"payload", "{}"}})

	page := show(t, monitor.Queues(pool, rdb, []string{stream, "events:nobody-" + uuid.NewString()}))
	for _, want := range []string{
		`lumen_queue_waiting{queue="conversion"} 2`,
		`lumen_queue_waiting{queue="moderation"} 1`,
		`lumen_queue_waiting{queue="moderator"} 1`,
		`lumen_queue_waiting{queue="subtitles"} 0`,
		`lumen_queue_waiting{queue="events"} 0`,
		`lumen_conversions_failed_day 0`,
		`lumen_stream_waiting{stream="` + stream + `",group="work"} 2`,
		`lumen_stream_pending{stream="` + stream + `",group="work"} 1`,
		`lumen_stream_dead{stream="` + stream + `"} 1`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("no %s in\n%s", want, page)
		}
	}

	pool.Close()
	if page := show(t, monitor.Queues(pool, rdb, nil)); !strings.Contains(page, "go_goroutines") {
		t.Error("without the database the other numbers disappear")
	}
}

func TestReady(t *testing.T) {
	pool, rdb := testenv.Database(t), testenv.Redis(t)
	page := show(t, monitor.Ready(pool, rdb))
	if !strings.Contains(page, `lumen_dependency_up{name="postgres"} 1`) || !strings.Contains(page, `lumen_dependency_up{name="redis"} 1`) {
		t.Errorf("the servers do not answer:\n%s", page)
	}
	pool.Close()
	if page := show(t, monitor.Ready(pool, rdb)); !strings.Contains(page, `lumen_dependency_up{name="postgres"} 0`) {
		t.Errorf("a closed database is not shown:\n%s", page)
	}
}

func TestServeEnds(_ *testing.T) {
	monitor.Serve(context.Background(), "", discard)
	monitor.Serve(context.Background(), "wrong address", discard)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	monitor.Serve(ctx, "127.0.0.1:0", discard)
}
