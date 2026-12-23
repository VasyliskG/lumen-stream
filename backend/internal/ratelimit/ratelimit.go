// Package ratelimit counts requests in Redis with fixed time windows.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// Rule allows Max hits per Window for every key.
type Rule struct {
	Name   string
	Max    int64
	Window time.Duration
}

// Limiter stores the counters in Redis, so all processes share them.
type Limiter struct {
	rdb *redis.Client
}

// New returns a limiter that uses the given client.
func New(rdb *redis.Client) *Limiter {
	return &Limiter{rdb: rdb}
}

// Hit counts one request. When the limit is exceeded, it returns the time
// left until the window ends; otherwise it returns zero.
func (l *Limiter) Hit(ctx context.Context, rule Rule, key string) (time.Duration, error) {
	k := redisKey(rule, key)
	pipe := l.rdb.TxPipeline()
	count := pipe.Incr(ctx, k)
	pipe.ExpireNX(ctx, k, rule.Window)
	ttl := pipe.PTTL(ctx, k)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, fmt.Errorf("rate limit %s: %w", rule.Name, err)
	}
	if count.Val() <= rule.Max {
		return 0, nil
	}
	return max(ttl.Val(), time.Second), nil
}

// Reset forgets the hits of a key.
func (l *Limiter) Reset(ctx context.Context, rule Rule, key string) error {
	if err := l.rdb.Del(ctx, redisKey(rule, key)).Err(); err != nil {
		return fmt.Errorf("reset rate limit %s: %w", rule.Name, err)
	}
	return nil
}

// redisKey hashes the key, so emails and addresses are not stored in Redis.
func redisKey(rule Rule, key string) string {
	sum := sha256.Sum256([]byte(key))
	return "ratelimit:" + rule.Name + ":" + hex.EncodeToString(sum[:16])
}
