package ratelimit

import (
	"crypto/sha256"
	"testing"
	"time"
)

func TestMemoryRefillAndCleanup(t *testing.T) {
	limiter := NewMemory(5, time.Minute)
	key := sha256.Sum256([]byte("first key"))
	other := sha256.Sum256([]byte("second key"))
	now := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range 5 {
		if ok, _ := limiter.allowAt(key, now); !ok {
			t.Fatalf("attempt %d was blocked", i+1)
		}
	}
	if ok, wait := limiter.allowAt(key, now); ok || wait != 12*time.Second {
		t.Fatalf("sixth attempt allowed=%v, retry=%v", ok, wait)
	}
	if ok, _ := limiter.allowAt(other, now); !ok {
		t.Fatal("separate key should have a full bucket")
	}
	if ok, _ := limiter.allowAt(key, now.Add(12*time.Second)); !ok {
		t.Fatal("a token should have refilled after 12 seconds")
	}
	if ok, _ := limiter.allowAt(key, now.Add(time.Minute)); !ok {
		t.Fatal("the active key should still allow attempts")
	}
	if _, exists := limiter.buckets[other]; exists {
		t.Fatal("stale bucket was not cleaned up")
	}
}
