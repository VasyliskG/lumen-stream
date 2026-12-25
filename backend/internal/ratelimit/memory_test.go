package ratelimit

import (
	"strconv"
	"testing"
	"time"
)

func TestMemory(t *testing.T) {
	m := newMemory()
	rule := Rule{Max: 2, Window: time.Minute}
	start := time.Now()
	for _, step := range []struct {
		key   string
		after time.Duration
		want  time.Duration
	}{
		{"a", 0, 0},
		{"a", time.Second, 0},
		{"a", 10 * time.Second, 50 * time.Second},
		{"b", 10 * time.Second, 0},
		{"a", 59*time.Second + 900*time.Millisecond, time.Second},
		{"a", time.Minute, 0}, // a new window
	} {
		if got := m.hit(step.key, rule, start.Add(step.after)); got != step.want {
			t.Errorf("%s after %v: wait = %v, want %v", step.key, step.after, got, step.want)
		}
	}
}

func TestMemoryIsBounded(t *testing.T) {
	m := newMemory()
	rule := Rule{Max: 1, Window: time.Minute}
	now := time.Now()
	for i := range maxWindows + 10 {
		m.hit(strconv.Itoa(i), rule, now)
	}
	if n := len(m.windows); n != maxWindows {
		t.Errorf("windows = %d, want %d", n, maxWindows)
	}
	m.hit("later", rule, now.Add(time.Hour))
	if n := len(m.windows); n != 1 {
		t.Errorf("windows = %d after all have ended, want 1", n)
	}
}
