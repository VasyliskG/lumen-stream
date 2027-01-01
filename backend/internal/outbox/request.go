package outbox

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/VasyliskG/lumen-stream/backend/internal/logs"
)

// The number of the request stands in the payload next to the fields of the event. The
// handlers do not know this field and ignore it.
type numbered struct {
	RequestID string    `json:"requestId"`
	VideoID   uuid.UUID `json:"videoId"`
}

func withRequest(payload []byte, id string) []byte {
	if id == "" || len(payload) < 2 || payload[0] != '{' {
		return payload
	}
	field := `{"requestId":"` + id + `"`
	if payload[1] != '}' {
		field += ","
	}
	return append([]byte(field), payload[1:]...)
}

// RequestID returns the number of the request that has made the event, or an empty one.
func RequestID(payload []byte) string {
	var event numbered
	_ = json.Unmarshal(payload, &event) // the handler reports broken events
	return event.RequestID
}

// VideoID returns the video that the event is about, if there is one. The log gets only this
// and not the payload, where a future event may have something private.
func VideoID(payload []byte) (uuid.UUID, bool) {
	var event numbered
	_ = json.Unmarshal(payload, &event)
	return event.VideoID, event.VideoID != uuid.Nil
}

// WithRequestOf returns a context with the number of the request that has made the last
// event of the topic about this video. It is only for the log, so without an answer the
// context stays as it is.
func WithRequestOf(ctx context.Context, pool *pgxpool.Pool, topic Topic, video uuid.UUID) context.Context {
	var payload []byte
	// The newest events come first, and the one of a waiting video is among them.
	err := pool.QueryRow(ctx, `
		SELECT payload FROM outbox_events
		WHERE topic = $1 AND payload->>'videoId' = $2 AND payload ? 'requestId'
		ORDER BY id DESC LIMIT 1`, string(topic), video.String()).Scan(&payload)
	if id := RequestID(payload); err == nil && id != "" {
		return logs.WithRequest(ctx, id)
	}
	return ctx
}
