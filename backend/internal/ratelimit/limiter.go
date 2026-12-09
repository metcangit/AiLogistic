package ratelimit

import (
	"crypto/sha256"
	"math"
	"sync"
	"time"
)

type Limiter interface {
	Allow(key string) (allowed bool, retryAfter time.Duration)
}

type bucket struct {
	tokens float64
	last   time.Time
}

const maxBuckets = 65_536

type Memory struct {
	mu        sync.Mutex
	burst     float64
	window    time.Duration
	buckets   map[[32]byte]bucket
	nextSweep time.Time
}

func NewMemory(burst int, window time.Duration) *Memory {
	return &Memory{burst: float64(burst), window: window, buckets: make(map[[32]byte]bucket)}
}

func (m *Memory) Allow(key string) (bool, time.Duration) {
	return m.allowAt(sha256.Sum256([]byte(key)), time.Now().UTC())
}

func (m *Memory) allowAt(key [32]byte, now time.Time) (bool, time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// A bucket left idle for a full refill window can be recreated at full capacity.
	if !now.Before(m.nextSweep) {
		for key, entry := range m.buckets {
			if now.Sub(entry.last) >= m.window {
				delete(m.buckets, key)
			}
		}
		m.nextSweep = now.Add(m.window)
	}
	entry, exists := m.buckets[key]
	if !exists {
		if len(m.buckets) >= maxBuckets {
			return false, m.nextSweep.Sub(now)
		}
		entry = bucket{tokens: m.burst, last: now}
	}
	elapsed := max(0, now.Sub(entry.last))
	entry.tokens = min(m.burst, entry.tokens+float64(elapsed)*m.burst/float64(m.window))
	if now.After(entry.last) {
		entry.last = now
	}

	allowed := entry.tokens >= 1
	if allowed {
		entry.tokens--
	}
	m.buckets[key] = entry
	if allowed {
		return true, 0
	}
	wait := time.Duration(math.Ceil((1 - entry.tokens) * float64(m.window) / m.burst))
	return false, wait
}
