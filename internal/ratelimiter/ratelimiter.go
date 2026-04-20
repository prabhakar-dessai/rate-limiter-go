package ratelimiter

import (
	"sync"
	"time"
)

// Limiter decides whether a request from userID is permitted.
// Allow returns (true, 0) if allowed, or (false, retryAfter) where
// retryAfter is the number of seconds until the next slot opens.
type Limiter interface {
	Allow(userID string) (allowed bool, retryAfter int)
}

// userBucket holds the sliding-window log for one user.
type userBucket struct {
	mu         sync.Mutex
	timestamps []time.Time
}

// SlidingWindowLimiter implements Limiter with a per-user sliding window log.
// It gives exact "N requests in any rolling window" semantics, with no
// boundary-burst artifact.
type SlidingWindowLimiter struct {
	mu      sync.RWMutex
	buckets map[string]*userBucket
	limit   int
	window  time.Duration
}

func NewSlidingWindowLimiter(limit int, window time.Duration) *SlidingWindowLimiter {
	return &SlidingWindowLimiter{
		buckets: make(map[string]*userBucket),
		limit:   limit,
		window:  window,
	}
}

func (l *SlidingWindowLimiter) Allow(userID string) (bool, int) {
	b := l.getOrCreateBucket(userID)

	b.mu.Lock()
	defer b.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)

	// Prune expired timestamps in-place to avoid allocation.
	valid := b.timestamps[:0]
	for _, t := range b.timestamps {
		if t.After(cutoff) {
			valid = append(valid, t)
		}
	}
	b.timestamps = valid

	if len(b.timestamps) >= l.limit {
		// Oldest timestamp tells us when the next slot opens.
		retryAfter := int(b.timestamps[0].Add(l.window).Sub(now).Seconds()) + 1
		return false, retryAfter
	}

	b.timestamps = append(b.timestamps, now)
	return true, 0
}

// getOrCreateBucket returns the bucket for userID, creating it if necessary.
// Uses double-checked locking so the write lock is only taken on first access.
func (l *SlidingWindowLimiter) getOrCreateBucket(userID string) *userBucket {
	l.mu.RLock()
	b, ok := l.buckets[userID]
	l.mu.RUnlock()
	if ok {
		return b
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	// Re-check: another goroutine may have inserted while we waited.
	if b, ok = l.buckets[userID]; ok {
		return b
	}
	b = &userBucket{}
	l.buckets[userID] = b
	return b
}
