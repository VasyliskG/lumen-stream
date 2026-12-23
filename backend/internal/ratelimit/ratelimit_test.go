package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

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
