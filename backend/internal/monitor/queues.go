package monitor

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/monitor/monitordb"
)

// Queues returns a collector of the work that waits in the database and in the streams.
// Every worker shows the same numbers, so the panels take the largest, not the sum.
func Queues(pool *pgxpool.Pool, rdb *redis.Client, streams []string) Collector {
	q := monitordb.New(pool)
	return func(ctx context.Context, w io.Writer) error {
		rows, err := q.CountQueues(ctx)
		if err != nil {
			return fmt.Errorf("count the queues: %w", err)
		}
		for _, row := range rows {
			_, _ = fmt.Fprintf(w, "lumen_queue_waiting{queue=%q} %d\n", row.Queue, row.Waiting)
		}
		failed, err := q.CountFailedConversions(ctx)
		if err != nil {
			return fmt.Errorf("count failed conversions: %w", err)
		}
		_, _ = fmt.Fprintf(w, "lumen_conversions_failed_day %d\n", failed)
		for _, stream := range streams {
			if err := writeStream(ctx, w, rdb, stream); err != nil {
				return err
			}
		}
		return nil
	}
}

func writeStream(ctx context.Context, w io.Writer, rdb *redis.Client, stream string) error {
	groups, err := rdb.XInfoGroups(ctx, stream).Result()
	if err != nil && !strings.Contains(err.Error(), "no such key") {
		return fmt.Errorf("read the groups of %s: %w", stream, err)
	}
	for _, g := range groups {
		// Redis does not know the lag after some deletions, and says so with -1.
		_, _ = fmt.Fprintf(w, "lumen_stream_waiting{stream=%q,group=%q} %d\n", stream, g.Name, max(g.Lag, 0))
		_, _ = fmt.Fprintf(w, "lumen_stream_pending{stream=%q,group=%q} %d\n", stream, g.Name, g.Pending)
	}
	dead, err := rdb.XLen(ctx, stream+":dead").Result()
	if err != nil {
		return fmt.Errorf("count dead events of %s: %w", stream, err)
	}
	_, err = fmt.Fprintf(w, "lumen_stream_dead{stream=%q} %d\n", stream, dead)
	return err
}
