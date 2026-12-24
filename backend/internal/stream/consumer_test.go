package stream_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/database"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
	"github.com/VasyliskG/lumen-stream/backend/internal/stream"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"

	"github.com/jackc/pgx/v5"
)

const waitLimit = 10 * time.Second

// start runs a consumer until the returned function is called.
func start(t *testing.T, c *stream.Consumer) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Go(func() { c.Run(ctx) })
	stop = func() {
		cancel()
		wg.Wait()
	}
	t.Cleanup(stop)
	return stop
}

func newConsumer(rdb *redis.Client, name string, handler stream.Handler) *stream.Consumer {
	return &stream.Consumer{
		Redis: rdb, Logger: slog.New(slog.DiscardHandler), Stream: name, Group: "test", Name: uuid.NewString(),
		Handler: handler, Idle: 150 * time.Millisecond, Deliveries: 3,
	}
}

func newStream(t *testing.T, rdb *redis.Client) string {
	t.Helper()
	name := "test:" + uuid.NewString()
	t.Cleanup(func() { rdb.Del(context.Background(), name, name+":dead") })
	return name
}

func add(t *testing.T, rdb *redis.Client, name, payload string) {
	t.Helper()
	if err := rdb.XAdd(context.Background(), &redis.XAddArgs{Stream: name, Values: []any{"payload", payload}}).Err(); err != nil {
		t.Fatal(err)
	}
}

func receive(t *testing.T, ch <-chan string) string {
	t.Helper()
	select {
	case got := <-ch:
		return got
	case <-time.After(waitLimit):
		t.Fatal("the event did not come")
		return ""
	}
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(waitLimit); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("timeout: %s", what)
}

func pending(rdb *redis.Client, name string) int64 {
	p, err := rdb.XPending(context.Background(), name, "test").Result()
	if err != nil {
		return -1
	}
	return p.Count
}

func TestFailedEventComesAgain(t *testing.T) {
	rdb := testenv.Redis(t)
	name := newStream(t, rdb)
	got := make(chan string, 10)
	failures := 1
	start(t, newConsumer(rdb, name, func(_ context.Context, payload json.RawMessage) error {
		got <- string(payload)
		if failures > 0 {
			failures--
			return errors.New("try later")
		}
		return nil
	}))
	add(t, rdb, name, `"a"`)

	for range 2 {
		if payload := receive(t, got); payload != `"a"` {
			t.Errorf("payload = %s", payload)
		}
	}
	eventually(t, "the event is confirmed", func() bool { return pending(rdb, name) == 0 })
	if n := rdb.XLen(context.Background(), name+":dead").Val(); n != 0 {
		t.Errorf("dead events = %d, want 0", n)
	}
}

func TestHopelessEventGoesToTheDeadStream(t *testing.T) {
	rdb := testenv.Redis(t)
	name := newStream(t, rdb)
	calls := make(chan string, 10)
	start(t, newConsumer(rdb, name, func(context.Context, json.RawMessage) error {
		calls <- ""
		return errors.New("broken")
	}))
	add(t, rdb, name, `"b"`)

	eventually(t, "the event is dead", func() bool { return rdb.XLen(context.Background(), name+":dead").Val() == 1 })
	eventually(t, "the event is confirmed", func() bool { return pending(rdb, name) == 0 })
	if len(calls) != 3 {
		t.Errorf("tries = %d, want 3", len(calls))
	}
}

func TestLongJobIsNotGivenToAnotherWorker(t *testing.T) {
	rdb := testenv.Redis(t)
	name := newStream(t, rdb)
	calls := make(chan string, 10)
	handler := func(context.Context, json.RawMessage) error {
		calls <- ""
		time.Sleep(700 * time.Millisecond) // several idle periods
		return nil
	}
	start(t, newConsumer(rdb, name, handler))
	start(t, newConsumer(rdb, name, handler))
	add(t, rdb, name, `"c"`)

	receive(t, calls)
	eventually(t, "the event is confirmed", func() bool { return pending(rdb, name) == 0 })
	if len(calls) != 0 {
		t.Error("the event was handled twice")
	}
}

func TestStoppedWorkerLeavesTheEventToAnother(t *testing.T) {
	rdb := testenv.Redis(t)
	name := newStream(t, rdb)
	calls := make(chan string, 10)
	stop := start(t, newConsumer(rdb, name, func(ctx context.Context, _ json.RawMessage) error {
		calls <- "first"
		<-ctx.Done()
		return ctx.Err()
	}))
	add(t, rdb, name, `"d"`)
	receive(t, calls)
	stop()

	start(t, newConsumer(rdb, name, func(context.Context, json.RawMessage) error {
		calls <- "second"
		return nil
	}))
	if who := receive(t, calls); who != "second" {
		t.Errorf("handled by %s", who)
	}
}

func TestRelayPublishesCommittedEventsOnce(t *testing.T) {
	pool, rdb := testenv.Database(t), testenv.Redis(t)
	ctx := context.Background()
	topic := outbox.Topic("test." + uuid.NewString())
	t.Cleanup(func() { rdb.Del(ctx, topic.Stream()) })

	rollback := errors.New("roll back")
	for i, result := range []error{nil, rollback, nil} {
		err := database.InTx(ctx, pool, func(tx pgx.Tx) error {
			if err := outbox.Add(ctx, tx, topic, i); err != nil {
				return err
			}
			return result
		})
		if !errors.Is(err, result) {
			t.Fatal(err)
		}
	}

	relay := outbox.NewRelay(pool, rdb, slog.New(slog.DiscardHandler))
	for _, want := range []int{2, 0} {
		if n, err := relay.Publish(ctx); err != nil || n != want {
			t.Fatalf("published %d events, %v; want %d", n, err, want)
		}
	}
	messages, err := rdb.XRange(ctx, topic.Stream(), "-", "+").Result()
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[0].Values["payload"] != "0" || messages[1].Values["payload"] != "2" {
		t.Errorf("messages = %v, want 0 and 2 in order", messages)
	}
}
