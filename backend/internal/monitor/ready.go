package monitor

import (
	"context"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// Ready returns a collector that says whether the api reaches what it needs. The server
// itself answers without them, so its health alone does not show that the site works.
func Ready(pool *pgxpool.Pool, rdb *redis.Client) Collector {
	return func(ctx context.Context, w io.Writer) error {
		for _, part := range []struct {
			name string
			err  error
		}{{"postgres", pool.Ping(ctx)}, {"redis", rdb.Ping(ctx).Err()}} {
			up := 1
			if part.err != nil {
				up = 0
			}
			if _, err := fmt.Fprintf(w, "lumen_dependency_up{name=%q} %d\n", part.name, up); err != nil {
				return err
			}
		}
		return nil
	}
}
