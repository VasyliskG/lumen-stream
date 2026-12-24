package outbox

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	relayInterval = time.Second
	relayBatch    = 100
	// Streams are trimmed to about this length; delivered events are not needed.
	streamLength = 10_000
)

// Relay moves stored events to Redis Streams. An event can be delivered twice if
// the process stops between Redis and the database, so handlers are idempotent.
type Relay struct {
	pool   *pgxpool.Pool
	rdb    *redis.Client
	logger *slog.Logger
}

// NewRelay returns a relay. Several relays can run at the same time.
func NewRelay(pool *pgxpool.Pool, rdb *redis.Client, logger *slog.Logger) *Relay {
	return &Relay{pool: pool, rdb: rdb, logger: logger}
}

// Run publishes events until the context is cancelled.
func (r *Relay) Run(ctx context.Context) {
	ticker := time.NewTicker(relayInterval)
	defer ticker.Stop()
	for {
		n, err := r.Publish(ctx)
		if err != nil && ctx.Err() == nil {
			r.logger.Error("publish events", "error", err)
		}
		if n == relayBatch {
			continue // there may be more
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Publish moves one batch and returns its size.
func (r *Relay) Publish(ctx context.Context) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, topic, payload FROM outbox_events
			WHERE published_at IS NULL
			ORDER BY id
			LIMIT $1
			FOR UPDATE SKIP LOCKED`, relayBatch)
		if err != nil {
			return fmt.Errorf("read events: %w", err)
		}
		type event struct {
			ID      int64
			Topic   Topic
			Payload []byte
		}
		events, err := pgx.CollectRows(rows, pgx.RowToStructByPos[event])
		if err != nil {
			return fmt.Errorf("read events: %w", err)
		}
		if len(events) == 0 {
			return nil
		}
		ids := make([]int64, 0, len(events))
		for _, e := range events {
			err := r.rdb.XAdd(ctx, &redis.XAddArgs{
				Stream: e.Topic.Stream(), MaxLen: streamLength, Approx: true,
				Values: []any{"payload", e.Payload},
			}).Err()
			if err != nil {
				return fmt.Errorf("add event %d to the stream: %w", e.ID, err)
			}
			ids = append(ids, e.ID)
		}
		if _, err := tx.Exec(ctx, "UPDATE outbox_events SET published_at = now() WHERE id = ANY ($1)", ids); err != nil {
			return fmt.Errorf("mark events: %w", err)
		}
		n = len(events)
		return nil
	})
	return n, err
}
