package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const (
	recoveryInterval = 5 * time.Minute
	// maxQueued stops the recovery while so many events wait. It is far below the
	// length of a stream, so repeated events never push out the ones that wait.
	maxQueued = 1000
	readBatch = 1000
)

// Recovery repeats events that are lost. A stream keeps only the newest events,
// so a long outage or a restart of Redis without its data can drop the event of
// content that still waits for it, and nothing else would ever move that content.
type Recovery struct {
	pool    *pgxpool.Pool
	rdb     *redis.Client
	logger  *slog.Logger
	sources []Source
}

// Source is one kind of content that waits for a consumer group. Create it with
// NewSource.
type Source struct {
	group  string
	topics []Topic
	// lost returns the events for the waiting content that none of the queued
	// payloads is about.
	lost func(ctx context.Context, tx pgx.Tx, queued func() ([][]byte, error)) (events []any, queuedCount int, err error)
}

// NewSource describes content that the group handles. The function waiting
// returns the events that the content waits for now. They may come through any of
// the topics, and a lost one is repeated in the first.
func NewSource[E comparable](group string, waiting func(context.Context, pgx.Tx) ([]E, error), topics ...Topic) Source {
	return Source{group: group, topics: topics, lost: func(
		ctx context.Context, tx pgx.Tx, queued func() ([][]byte, error),
	) ([]any, int, error) {
		// The content goes first. An event that is handled in between is repeated
		// once more, which is harmless; in the other order a new one would look lost.
		events, err := waiting(ctx, tx)
		if err != nil || len(events) == 0 {
			return nil, 0, err
		}
		payloads, err := queued()
		if err != nil {
			return nil, 0, err
		}
		known := make(map[E]bool, len(payloads))
		for _, payload := range payloads {
			var event E
			if err := json.Unmarshal(payload, &event); err != nil {
				continue // the consumer reports broken events
			}
			known[event] = true
		}
		var lost []any
		for _, event := range events {
			if !known[event] {
				lost = append(lost, event)
			}
		}
		return lost, len(payloads), nil
	}}
}

// NewRecovery returns a recovery for the sources.
func NewRecovery(pool *pgxpool.Pool, rdb *redis.Client, logger *slog.Logger, sources ...Source) *Recovery {
	return &Recovery{pool: pool, rdb: rdb, logger: logger, sources: sources}
}

// Run looks for lost events until the context is cancelled.
func (r *Recovery) Run(ctx context.Context) {
	ticker := time.NewTicker(recoveryInterval)
	defer ticker.Stop()
	for {
		if _, err := r.Recover(ctx); err != nil && ctx.Err() == nil {
			r.logger.Error("recover lost events", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Recover repeats the lost events once and returns their number. While an event
// waits in the queue, for example because the moderation service does not
// answer, it is not lost, so the queue does not grow.
func (r *Recovery) Recover(ctx context.Context) (int, error) {
	total := 0
	for _, source := range r.sources {
		n, err := r.recover(ctx, source)
		if err != nil {
			return total, fmt.Errorf("recover %s: %w", source.topics[0], err)
		}
		if n > 0 {
			r.logger.Warn("lost events are repeated", "topic", source.topics[0], "count", n)
		}
		total += n
	}
	return total, nil
}

func (r *Recovery) recover(ctx context.Context, source Source) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		// Two workers would repeat the same event twice.
		var isFirst bool
		if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtext('outbox.recovery'))").Scan(&isFirst); err != nil {
			return fmt.Errorf("lock recovery: %w", err)
		}
		if !isFirst {
			return nil
		}
		lost, queued, err := source.lost(ctx, tx, func() ([][]byte, error) { return r.queued(ctx, tx, source) })
		if err != nil {
			return err
		}
		n = min(len(lost), max(maxQueued-queued, 0))
		for _, event := range lost[:n] {
			if err := Add(ctx, tx, source.topics[0], event); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// queued returns the payloads that the group still has to handle. The table goes
// before the streams, because the relay moves events in this direction.
func (r *Recovery) queued(ctx context.Context, tx pgx.Tx, source Source) ([][]byte, error) {
	rows, err := tx.Query(ctx,
		"SELECT payload FROM outbox_events WHERE published_at IS NULL AND topic = ANY ($1)", source.topics)
	if err != nil {
		return nil, fmt.Errorf("read stored events: %w", err)
	}
	payloads, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	if err != nil {
		return nil, fmt.Errorf("read stored events: %w", err)
	}
	for _, topic := range source.topics {
		start, err := r.firstUnhandled(ctx, topic.Stream(), source.group)
		if err != nil {
			return nil, err
		}
		for {
			messages, err := r.rdb.XRangeN(ctx, topic.Stream(), start, "+", readBatch).Result()
			if err != nil {
				return nil, fmt.Errorf("read stream %s: %w", topic.Stream(), err)
			}
			for _, m := range messages {
				payload, _ := m.Values["payload"].(string)
				payloads = append(payloads, []byte(payload))
			}
			if len(messages) < readBatch {
				break
			}
			start = "(" + messages[len(messages)-1].ID
		}
	}
	return payloads, nil
}

// firstUnhandled returns the start of the range with all events that the group
// has not confirmed. Some confirmed ones may be in it too: their content is
// repeated later, when the oldest event is done.
func (r *Recovery) firstUnhandled(ctx context.Context, stream, group string) (string, error) {
	groups, err := r.rdb.XInfoGroups(ctx, stream).Result()
	if err != nil {
		if strings.Contains(err.Error(), "no such key") {
			return "-", nil
		}
		return "", fmt.Errorf("read groups of %s: %w", stream, err)
	}
	for _, g := range groups {
		if g.Name != group {
			continue
		}
		if g.Pending == 0 {
			return "(" + g.LastDeliveredID, nil
		}
		pending, err := r.rdb.XPending(ctx, stream, group).Result()
		if err != nil {
			return "", fmt.Errorf("read pending events of %s: %w", stream, err)
		}
		if pending.Count == 0 {
			return "(" + g.LastDeliveredID, nil // confirmed in the meantime
		}
		return pending.Lower, nil
	}
	return "-", nil // the group reads the stream from the start
}
