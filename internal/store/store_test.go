package store

import (
	"sync"
	"testing"
)

func TestRecordAndStats(t *testing.T) {
	s := NewMemoryStore()
	s.RecordAllowed("alice")
	s.RecordAllowed("alice")
	s.RecordRejected("alice")
	s.RecordAllowed("bob")

	stats := s.Stats()

	if stats["alice"].Total != 3 || stats["alice"].Allowed != 2 || stats["alice"].Rejected != 1 {
		t.Errorf("alice stats incorrect: %+v", stats["alice"])
	}
	if stats["bob"].Total != 1 || stats["bob"].Allowed != 1 {
		t.Errorf("bob stats incorrect: %+v", stats["bob"])
	}
}

func TestStatsReturnsCopy(t *testing.T) {
	s := NewMemoryStore()
	s.RecordAllowed("alice")
	snap := s.Stats()
	snap["alice"] = UserStats{Total: 999}
	s.RecordAllowed("alice")

	stats := s.Stats()
	if stats["alice"].Total != 2 {
		t.Errorf("expected 2, got %d — Stats() did not return an independent copy", stats["alice"].Total)
	}
}

func TestConcurrentRecord(t *testing.T) {
	s := NewMemoryStore()
	const n = 1000
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			s.RecordAllowed("user1")
		}()
	}
	wg.Wait()

	stats := s.Stats()
	if stats["user1"].Total != n {
		t.Errorf("expected %d total, got %d", n, stats["user1"].Total)
	}
}

func TestEmptyStats(t *testing.T) {
	s := NewMemoryStore()
	stats := s.Stats()
	if stats == nil {
		t.Error("Stats() should return an empty map, not nil")
	}
	if len(stats) != 0 {
		t.Errorf("expected empty map, got %d entries", len(stats))
	}
}
