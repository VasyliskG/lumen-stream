// Package ratelimit counts the requests of every client in Redis.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const window = time.Minute

// Limiter stores the counters in Redis, so all copies of the service share them.
type Limiter struct {
	rdb *redis.Client
}

// New returns a limiter that uses the given client.
func New(rdb *redis.Client) *Limiter {
	return &Limiter{rdb: rdb}
}

// Hit counts one request. When the client has used its limit for the current
// minute, it returns the time left until the next one; otherwise it returns zero.
func (l *Limiter) Hit(ctx context.Context, clientID uuid.UUID, perMinute int32) (time.Duration, error) {
	// The platform uses the same Redis, so the key names the service.
	key := "moderation:ratelimit:" + clientID.String()
	pipe := l.rdb.TxPipeline()
	count := pipe.Incr(ctx, key)
	pipe.ExpireNX(ctx, key, window)
	ttl := pipe.PTTL(ctx, key)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("rate limit: %w", err)
	}
	if count.Val() <= int64(perMinute) {
		return 0, nil
	}
	return max(ttl.Val(), time.Second), nil
}
