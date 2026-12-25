package outbox_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

const group = "checkers"

type env struct {
	t        *testing.T
	pool     *pgxpool.Pool
	rdb      *redis.Client
	relay    *outbox.Relay
	recovery *outbox.Recovery
	first    outbox.Topic
	second   outbox.Topic
	waiting  []outbox.CommentEvent
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{
		t: t, pool: testenv.Database(t), rdb: testenv.Redis(t),
		first: outbox.Topic("test." + uuid.NewString()), second: outbox.Topic("test." + uuid.NewString()),
	}
	t.Cleanup(func() { e.rdb.Del(context.Background(), e.first.Stream(), e.second.Stream()) })
	logger := slog.New(slog.DiscardHandler)
	e.relay = outbox.NewRelay(e.pool, e.rdb, logger)
	e.recovery = outbox.NewRecovery(e.pool, e.rdb, logger, outbox.NewSource(group,
		func(context.Context, pgx.Tx) ([]outbox.CommentEvent, error) { return e.waiting, nil }, e.first, e.second))
	return e
}

// submit stores an event of new content that waits from now on.
func (e *env) submit(topic outbox.Topic) outbox.CommentEvent {
	e.t.Helper()
	event := outbox.CommentEvent{CommentID: uuid.New(), ContentVersion: 1}
	if err := database.InTx(e.t.Context(), e.pool, func(tx pgx.Tx) error {
		return outbox.Add(e.t.Context(), tx, topic, event)
	}); err != nil {
		e.t.Fatal(err)
	}
	e.waiting = append(e.waiting, event)
	return event
}

func (e *env) publish() {
	e.t.Helper()
	if _, err := e.relay.Publish(e.t.Context()); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) wantRecovered(want int) {
	e.t.Helper()
	got, err := e.recovery.Recover(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	if got != want {
		e.t.Errorf("recovered %d events, want %d", got, want)
	}
}

// read takes the next message like a consumer and does not confirm it.
func (e *env) read(topic outbox.Topic) (id string) {
	e.t.Helper()
	err := e.rdb.XGroupCreateMkStream(e.t.Context(), topic.Stream(), group, "0").Err()
	if err != nil && !redis.HasErrorPrefix(err, "BUSYGROUP") {
		e.t.Fatal(err)
	}
	streams, err := e.rdb.XReadGroup(e.t.Context(), &redis.XReadGroupArgs{
		Streams: []string{topic.Stream(), ">"}, Group: group, Consumer: "test", Count: 1, Block: time.Second,
	}).Result()
	if err != nil {
		e.t.Fatal(err)
	}
	return streams[0].Messages[0].ID
}

func (e *env) confirm(topic outbox.Topic, id string) {
	e.t.Helper()
	if err := e.rdb.XAck(e.t.Context(), topic.Stream(), group, id).Err(); err != nil {
		e.t.Fatal(err)
	}
}

func TestQueuedEventsAreNotRepeated(t *testing.T) {
	e := newEnv(t)
	e.wantRecovered(0)
	e.submit(e.first)
	e.submit(e.second)
	e.wantRecovered(0) // still in the database
	e.publish()
	e.wantRecovered(0) // nobody has read the streams yet
	// The service does not answer: the events are delivered and never confirmed.
	e.read(e.first)
	e.read(e.second)
	for range 3 {
		e.wantRecovered(0)
	}
	e.submit(e.first)
	e.publish()
	e.wantRecovered(0) // one is tried again and one is new
}

func TestLostEventsAreRepeatedOnce(t *testing.T) {
	e := newEnv(t)
	e.submit(e.first)
	e.submit(e.second)
	e.publish()
	e.read(e.first)
	if err := e.rdb.Del(e.t.Context(), e.first.Stream(), e.second.Stream()).Err(); err != nil {
		t.Fatal(err)
	}
	e.wantRecovered(2)
	e.wantRecovered(0)
	e.publish()
	e.wantRecovered(0)
	if n := e.rdb.XLen(t.Context(), e.first.Stream()).Val(); n != 2 {
		t.Errorf("the first stream has %d events, want 2", n)
	}
}

func TestTrimmedAndConfirmedEvents(t *testing.T) {
	e := newEnv(t)
	e.submit(e.first)
	e.submit(e.first)
	e.publish()
	// The stream has dropped the older event before anybody read it.
	if err := e.rdb.XTrimMaxLen(t.Context(), e.first.Stream(), 1).Err(); err != nil {
		t.Fatal(err)
	}
	e.wantRecovered(1)
	e.publish()

	// A confirmed event will not come again, so the content that still waits needs a new one.
	id := e.read(e.first)
	e.wantRecovered(0)
	e.confirm(e.first, id)
	e.wantRecovered(1)
}

func TestNewVersionNeedsItsOwnEvent(t *testing.T) {
	e := newEnv(t)
	e.submit(e.first)
	e.publish()
	e.waiting[0].ContentVersion = 2
	e.wantRecovered(1)
	e.wantRecovered(0)
}

// The queue has room for a limited number, the rest comes when it is shorter.
func TestRecoveryKeepsTheQueueShort(t *testing.T) {
	e := newEnv(t)
	for range 1200 {
		e.waiting = append(e.waiting, outbox.CommentEvent{CommentID: uuid.New(), ContentVersion: 1})
	}
	e.wantRecovered(1000)
	e.wantRecovered(0)
}

func TestRecoveryWithoutRedis(t *testing.T) {
	e := newEnv(t)
	e.submit(e.first)
	e.publish()
	_ = e.rdb.Close()
	if n, err := e.recovery.Recover(t.Context()); !errors.Is(err, redis.ErrClosed) || n != 0 {
		t.Errorf("recovered %d, error %v; nothing is known about the queue", n, err)
	}
}
