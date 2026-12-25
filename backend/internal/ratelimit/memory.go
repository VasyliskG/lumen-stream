package ratelimit

import (
	"sync"
	"time"
)

const (
	// maxWindows bounds the memory during an attack from many addresses, to about
	// 20 MB.
	maxWindows    = 100_000
	sweepInterval = time.Minute
)

// memory counts hits in the process while Redis is not available. Every process
// has its own counters.
type memory struct {
	mu      sync.Mutex
	windows map[string]window
	swept   time.Time
}

type window struct {
	hits int64
	ends time.Time
}

func newMemory() *memory {
	return &memory{windows: map[string]window{}}
}

// hit works like Limiter.Hit.
func (m *memory) hit(key string, rule Rule, now time.Time) time.Duration {
	m.mu.Lock()
	defer m.mu.Unlock()
	if now.Sub(m.swept) >= sweepInterval {
		m.swept = now
		for k, w := range m.windows {
			if !now.Before(w.ends) {
				delete(m.windows, k)
			}
		}
	}

	w, known := m.windows[key]
	if !known && len(m.windows) >= maxWindows {
		// Any other window goes. An attacker with so many addresses gains nothing
		// from it, and refusing new ones would lock everybody out.
		for k := range m.windows {
			delete(m.windows, k)
			break
		}
	}
	if !now.Before(w.ends) {
		w = window{ends: now.Add(rule.Window)}
	}
	w.hits++
	m.windows[key] = w
	if w.hits <= rule.Max {
		return 0
	}
	return max(w.ends.Sub(now), time.Second)
}

func (m *memory) forget(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.windows, key)
}
