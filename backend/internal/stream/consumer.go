// Package stream runs background handlers for events in Redis Streams.
package stream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/logs"
	"github.com/VasyliskG/lumen-stream/backend/internal/monitor"
	"github.com/VasyliskG/lumen-stream/backend/internal/outbox"
)

const (
	readTimeout = 2 * time.Second
	// A message that nobody confirms for this long is given to another worker.
	defaultIdle = time.Minute
	// After this many deliveries a message goes to the dead stream. With one try
	// per minute this survives an outage of more than an hour.
	defaultDeliveries = 100
)

// Handler processes the payload of one event. An event can come twice, so the
// handler must be idempotent. After an error the event comes again later.
type Handler func(ctx context.Context, payload json.RawMessage) error

// Consumer reads one stream as a member of a consumer group.
type Consumer struct {
	Redis   *redis.Client
	Logger  *slog.Logger
	Stream  string
	Group   string // one group per kind of work
	Name    string // unique per process
	Handler Handler
	// Idle is the pause before a failed or abandoned message is tried again.
	Idle time.Duration
	// Deliveries is the number of tries.
	Deliveries int64
}

// Run handles messages one by one until the context is cancelled.
func (c *Consumer) Run(ctx context.Context) {
	if c.Idle == 0 {
		c.Idle = defaultIdle
	}
	if c.Deliveries == 0 {
		c.Deliveries = defaultDeliveries
	}
	for ctx.Err() == nil {
		if err := c.next(ctx); err != nil && ctx.Err() == nil {
			c.Logger.Error("read stream", "stream", c.Stream, "error", err)
			select {
			case <-ctx.Done():
			case <-time.After(readTimeout):
			}
		}
	}
}

// next handles an abandoned message if there is one, otherwise a new one.
func (c *Consumer) next(ctx context.Context) error {
	messages, _, err := c.Redis.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream: c.Stream, Group: c.Group, Consumer: c.Name, MinIdle: c.Idle, Start: "0", Count: 1,
	}).Result()
	if err != nil && strings.HasPrefix(err.Error(), "NOGROUP") {
		return c.createGroup(ctx)
	}
	if err != nil {
		return fmt.Errorf("claim messages: %w", err)
	}
	if len(messages) == 0 {
		streams, err := c.Redis.XReadGroup(ctx, &redis.XReadGroupArgs{
			Streams: []string{c.Stream, ">"}, Group: c.Group, Consumer: c.Name, Count: 1, Block: readTimeout,
		}).Result()
		if errors.Is(err, redis.Nil) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read messages: %w", err)
		}
		messages = streams[0].Messages
	}
	for _, m := range messages {
		if err := c.handle(ctx, m); err != nil {
			return err
		}
	}
	return nil
}

func (c *Consumer) createGroup(ctx context.Context) error {
	err := c.Redis.XGroupCreateMkStream(ctx, c.Stream, c.Group, "0").Err()
	if err != nil && !strings.HasPrefix(err.Error(), "BUSYGROUP") {
		return fmt.Errorf("create group: %w", err)
	}
	return nil
}

func (c *Consumer) handle(ctx context.Context, m redis.XMessage) error {
	log := c.Logger.With("stream", c.Stream, "message", m.ID)
	payload, _ := m.Values["payload"].(string)
	// The lines of the handler get the number of the request that has made the event.
	if id := outbox.RequestID([]byte(payload)); id != "" {
		ctx = logs.WithRequest(ctx, id)
	}
	if id, ok := outbox.VideoID([]byte(payload)); ok {
		log = log.With("video", id)
	}
	started := time.Now()

	stop := c.keep(ctx, m.ID)
	err := c.Handler(ctx, json.RawMessage(payload))
	stop()

	if ctx.Err() != nil {
		return nil // the process stops; the message will be claimed later
	}
	if err != nil {
		tries, countErr := c.deliveries(ctx, m.ID)
		if countErr != nil {
			return countErr
		}
		log.ErrorContext(ctx, "handle event", "error", err, "try", tries)
		if tries < c.Deliveries {
			monitor.Event(c.Stream, c.Group, monitor.EventRepeated)
			return nil
		}
		dead := &redis.XAddArgs{Stream: c.Stream + ":dead", MaxLen: 1000, Approx: true, Values: []any{"payload", payload, "error", err.Error()}}
		if err := c.Redis.XAdd(ctx, dead).Err(); err != nil {
			return fmt.Errorf("move to the dead stream: %w", err)
		}
		monitor.Event(c.Stream, c.Group, monitor.EventDead)
	} else {
		monitor.Event(c.Stream, c.Group, monitor.EventDone)
		log.InfoContext(ctx, "event handled", "took", time.Since(started).Round(time.Millisecond))
	}
	if err := c.Redis.XAck(ctx, c.Stream, c.Group, m.ID).Err(); err != nil {
		return fmt.Errorf("confirm message: %w", err)
	}
	return nil
}

// keep tells Redis that the message is still being handled, so other workers do
// not claim it during a long job. It returns a function that stops this.
func (c *Consumer) keep(ctx context.Context, id string) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(c.Idle / 3)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				err := c.Redis.XClaimJustID(ctx, &redis.XClaimArgs{
					Stream: c.Stream, Group: c.Group, Consumer: c.Name, Messages: []string{id},
				}).Err()
				if err != nil && ctx.Err() == nil {
					c.Logger.Warn("prolong message", "stream", c.Stream, "message", id, "error", err)
				}
			}
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func (c *Consumer) deliveries(ctx context.Context, id string) (int64, error) {
	pending, err := c.Redis.XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: c.Stream, Group: c.Group, Start: id, End: id, Count: 1,
	}).Result()
	if err != nil {
		return 0, fmt.Errorf("count deliveries: %w", err)
	}
	if len(pending) == 0 {
		return 0, nil
	}
	return pending[0].RetryCount, nil
}
