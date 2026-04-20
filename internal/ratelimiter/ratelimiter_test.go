package ratelimiter

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestLimiter() *SlidingWindowLimiter {
	return NewSlidingWindowLimiter(5, time.Minute)
}

func TestAllowUnderLimit(t *testing.T) {
	l := newTestLimiter()
	for i := 0; i < 4; i++ {
		ok, _ := l.Allow("alice")
		if !ok {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}
}

func TestAllowAtLimit(t *testing.T) {
	l := newTestLimiter()
	for i := 0; i < 5; i++ {
		ok, _ := l.Allow("alice")
		if !ok {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}
	ok, retryAfter := l.Allow("alice")
	if ok {
		t.Fatal("6th request should be rejected")
	}
	if retryAfter <= 0 {
		t.Errorf("retryAfter should be positive, got %d", retryAfter)
	}
}

func TestWindowExpiry(t *testing.T) {
	l := NewSlidingWindowLimiter(5, 100*time.Millisecond)
	for i := 0; i < 5; i++ {
		l.Allow("alice")
	}
	ok, _ := l.Allow("alice")
	if ok {
		t.Fatal("6th request before window expiry should be rejected")
	}

	time.Sleep(110 * time.Millisecond)

	ok, _ = l.Allow("alice")
	if !ok {
		t.Fatal("request after window expiry should be allowed")
	}
}

func TestUsersAreIsolated(t *testing.T) {
	l := newTestLimiter()
	for i := 0; i < 5; i++ {
		l.Allow("alice")
	}
	ok, _ := l.Allow("bob")
	if !ok {
		t.Fatal("bob should not be affected by alice's rate limit")
	}
}

// TestConcurrentAllow is the critical race-condition test.
// 100 goroutines race to call Allow for the same user.
// Exactly 5 should succeed — no more, no less.
// Run with: go test -race
func TestConcurrentAllow(t *testing.T) {
	l := newTestLimiter()
	const goroutines = 100
	var allowed atomic.Int32

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			ok, _ := l.Allow("user1")
			if ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()

	if allowed.Load() != 5 {
		t.Errorf("expected exactly 5 allowed, got %d", allowed.Load())
	}
}

func TestRetryAfterIsReasonable(t *testing.T) {
	l := NewSlidingWindowLimiter(5, time.Minute)
	for i := 0; i < 5; i++ {
		l.Allow("alice")
	}
	_, retryAfter := l.Allow("alice")
	// Should be ≤60 seconds since the oldest timestamp was just set.
	if retryAfter > 60 {
		t.Errorf("retryAfter %d exceeds window of 60s", retryAfter)
	}
}
