package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"github.com/VasyliskG/lumen-stream/backend/internal/ratelimit"
	"github.com/VasyliskG/lumen-stream/backend/internal/testenv"
)

func TestLimiter(t *testing.T) {
	limiter := ratelimit.New(testenv.Redis(t))
	ctx := context.Background()
	rule := ratelimit.Rule{Name: "test", Max: 2, Window: time.Minute}
	key, other := uuid.NewString(), uuid.NewString()

	hit := func(key string) time.Duration {
		t.Helper()
		wait, err := limiter.Hit(ctx, rule, key)
		if err != nil {
			t.Fatal(err)
		}
		return wait
	}

	for i := range 2 {
		if wait := hit(key); wait != 0 {
			t.Fatalf("hit %d: wait = %v, want 0", i+1, wait)
		}
	}
	if wait := hit(key); wait <= 0 || wait > time.Minute {
		t.Errorf("third hit: wait = %v, want within the window", wait)
	}
	if wait := hit(other); wait != 0 {
		t.Errorf("another key: wait = %v, want 0", wait)
	}
	if err := limiter.Reset(ctx, rule, key); err != nil {
		t.Fatal(err)
	}
	if wait := hit(key); wait != 0 {
		t.Errorf("after reset: wait = %v, want 0", wait)
	}
}

func TestWithoutRedisOnlyStrictRulesWork(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"}) // nothing listens there
	t.Cleanup(func() { _ = rdb.Close() })
	limiter := ratelimit.New(rdb)
	strict := ratelimit.Rule{Name: "strict", Max: 2, Window: time.Minute, Strict: true}
	soft := ratelimit.Rule{Name: "soft", Max: 2, Window: time.Minute}

	hit := func(rule ratelimit.Rule) time.Duration {
		t.Helper()
		wait, err := limiter.Hit(t.Context(), rule, "key")
		if err == nil {
			t.Fatal("the failure of Redis is hidden")
		}
		return wait
	}
	for i := range 3 {
		if wait := hit(soft); wait != 0 {
			t.Errorf("soft hit %d: wait = %v, want 0", i+1, wait)
		}
		if wait := hit(strict); (wait > 0) != (i == 2) {
			t.Errorf("strict hit %d: wait = %v", i+1, wait)
		}
	}
	if err := limiter.Reset(t.Context(), strict, "key"); err == nil {
		t.Error("the failure of Redis is hidden")
	}
	if wait := hit(strict); wait != 0 {
		t.Errorf("after reset: wait = %v, want 0", wait)
	}
}
