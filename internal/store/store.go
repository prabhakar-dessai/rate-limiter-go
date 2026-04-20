package store

import "sync"

// UserStats holds counters for a single user.
type UserStats struct {
	Total    int64 `json:"total"`
	Allowed  int64 `json:"allowed"`
	Rejected int64 `json:"rejected"`
}

// Store is the interface for recording and retrieving per-user request stats.
type Store interface {
	RecordAllowed(userID string)
	RecordRejected(userID string)
	// Stats returns a deep copy — safe to read without holding any lock.
	Stats() map[string]UserStats
}

// MemoryStore is an in-memory, concurrent-safe Store implementation.
type MemoryStore struct {
	mu    sync.RWMutex
	stats map[string]*UserStats
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{stats: make(map[string]*UserStats)}
}

func (s *MemoryStore) RecordAllowed(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.getOrCreate(userID)
	e.Total++
	e.Allowed++
}

func (s *MemoryStore) RecordRejected(userID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.getOrCreate(userID)
	e.Total++
	e.Rejected++
}

// Stats returns a snapshot copy of all user stats.
func (s *MemoryStore) Stats() map[string]UserStats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]UserStats, len(s.stats))
	for id, v := range s.stats {
		out[id] = *v
	}
	return out
}

// getOrCreate must be called with s.mu write-locked.
func (s *MemoryStore) getOrCreate(userID string) *UserStats {
	if e, ok := s.stats[userID]; ok {
		return e
	}
	e := &UserStats{}
	s.stats[userID] = e
	return e
}
