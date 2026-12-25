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

// redisTimeout bounds the wait for Redis. The limits stand in front of ordinary
// pages, which must stay fast when Redis does not answer.
const redisTimeout = 300 * time.Millisecond

// Rule allows Max hits per Window for every key.
type Rule struct {
	Name   string
	Max    int64
	Window time.Duration
	// Strict keeps the limit without Redis: the process counts the hits itself.
	Strict bool
}

// Limiter stores the counters in Redis, so all processes share them.
type Limiter struct {
	rdb   *redis.Client
	local *memory
}

// New returns a limiter that uses the given client.
func New(rdb *redis.Client) *Limiter {
	return &Limiter{rdb: rdb, local: newMemory()}
}

// Hit counts one request. When the limit is exceeded, it returns the time
// left until the window ends; otherwise it returns zero. The time is valid also
// next to an error: without Redis only strict rules can be exceeded.
func (l *Limiter) Hit(ctx context.Context, rule Rule, key string) (time.Duration, error) {
	k := redisKey(rule, key)
	redisCtx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	pipe := l.rdb.TxPipeline()
	count := pipe.Incr(redisCtx, k)
	pipe.ExpireNX(redisCtx, k, rule.Window)
	ttl := pipe.PTTL(redisCtx, k)
	if _, err := pipe.Exec(redisCtx); err != nil {
		var wait time.Duration
		if rule.Strict {
			wait = l.local.hit(k, rule, time.Now())
		}
		return wait, fmt.Errorf("rate limit %s: %w", rule.Name, err)
	}
	if count.Val() <= rule.Max {
		return 0, nil
	}
	return max(ttl.Val(), time.Second), nil
}

// Reset forgets the hits of a key.
func (l *Limiter) Reset(ctx context.Context, rule Rule, key string) error {
	k := redisKey(rule, key)
	l.local.forget(k)
	redisCtx, cancel := context.WithTimeout(ctx, redisTimeout)
	defer cancel()
	if err := l.rdb.Del(redisCtx, k).Err(); err != nil {
		return fmt.Errorf("reset rate limit %s: %w", rule.Name, err)
	}
	return nil
}

// redisKey hashes the key, so emails and addresses are not stored in Redis.
func redisKey(rule Rule, key string) string {
	sum := sha256.Sum256([]byte(key))
	return "ratelimit:" + rule.Name + ":" + hex.EncodeToString(sum[:16])
}
