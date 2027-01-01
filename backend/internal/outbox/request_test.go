package outbox_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/VasyliskG/lumen-stream/backend/internal/logs"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

// The number of a request goes through the database, so the worker writes the same one.
func TestEventKeepsTheNumberOfTheRequest(t *testing.T) {
	pool := testenv.Database(t)
	id := strings.Repeat("0f", 16)
	video := outbox.VideoEvent{VideoID: uuid.New(), ContentVersion: 2}
	add := func(ctx context.Context) {
		t.Helper()
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			return outbox.Add(ctx, tx, outbox.VideoUploaded, video)
		}); err != nil {
			t.Fatal(err)
		}
	}
	add(logs.WithRequest(t.Context(), id))
	add(t.Context()) // repeated by the recovery, which has no request

	var payload []byte
	if err := pool.QueryRow(t.Context(), "SELECT payload FROM outbox_events ORDER BY id LIMIT 1").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	var stored outbox.VideoEvent
	if err := json.Unmarshal(payload, &stored); err != nil || stored != video {
		t.Errorf("the event is %s, %v", payload, err)
	}
	if got := outbox.RequestID(payload); got != id {
		t.Errorf("RequestID = %q", got)
	}
	if got, ok := outbox.VideoID(payload); !ok || got != video.VideoID {
		t.Errorf("VideoID = %s", got)
	}
	if _, ok := outbox.VideoID([]byte(`{"commentId":"a@example.com"}`)); ok {
		t.Error("an event about a comment has a video")
	}
	if got := logs.Request(outbox.WithRequestOf(t.Context(), pool, outbox.VideoUploaded, video.VideoID)); got != id {
		t.Errorf("the number of the video is %q", got)
	}
	if got := logs.Request(outbox.WithRequestOf(t.Context(), pool, outbox.VideoUploaded, uuid.New())); got != "" {
		t.Errorf("an unknown video has the number %q", got)
	}
}
