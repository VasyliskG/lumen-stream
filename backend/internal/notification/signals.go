package notification

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const (
	redisChannel = "live"
	// signalBatch limits the size of one message about a popular channel.
	signalBatch = 1000
)

// Names of the events in a stream.
const (
	eventNotification = "notification"
	eventVideoStatus  = "video_status"
	eventComment      = "comment"
	// eventSync says that some events may be lost, so everything is read again.
	eventSync = "sync"
)

// Event tells an open page what to read again. It has no data: the page asks the
// API, which checks the access and answers with the current state.
type Event struct {
	Name    string    `json:"name"`
	VideoID uuid.UUID `json:"videoId,omitzero"`
	PostID  uuid.UUID `json:"postId,omitzero"`
}

// signal is a message between processes in Redis Pub/Sub.
type signal struct {
	Event Event `json:"event"`
	// UserIDs are the receivers. For a comment without them it is everyone who
	// has the video or the post open.
	UserIDs []uuid.UUID `json:"userIds,omitempty"`
}

// Signals sends signals to the API servers. A signal reaches only the pages that
// are open now; the data itself is always in the database.
type Signals struct {
	rdb *redis.Client
}

// NewSignals returns a sender that uses the given client.
func NewSignals(rdb *redis.Client) *Signals {
	return &Signals{rdb: rdb}
}

func (s *Signals) notifyUsers(ctx context.Context, userIDs ...uuid.UUID) error {
	for batch := range slices.Chunk(userIDs, signalBatch) {
		if err := s.send(ctx, signal{Event: Event{Name: eventNotification}, UserIDs: batch}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Signals) send(ctx context.Context, sig signal) error {
	body, err := json.Marshal(sig)
	if err != nil {
		return fmt.Errorf("encode signal: %w", err)
	}
	if err := s.rdb.Publish(ctx, redisChannel, body).Err(); err != nil {
		return fmt.Errorf("send signal %s: %w", sig.Event.Name, err)
	}
	return nil
}
