package debugbar

import (
	"sync"
	"time"
)

type memoryEntry struct {
	id   string
	data Object
}

// MemoryStorage keeps the most recent datasets in memory.
//
// It is a good default for a long-running server during development: there
// is nothing to clean up, and the data is gone when the process stops.
type MemoryStorage struct {
	maxEntries int

	mu      sync.Mutex
	entries []memoryEntry
}

// NewMemoryStorage creates a storage that keeps at most maxEntries
// datasets, dropping the oldest first.
func NewMemoryStorage(maxEntries int) *MemoryStorage {
	return &MemoryStorage{maxEntries: max(maxEntries, 1)}
}

// Len returns the number of stored datasets.
func (s *MemoryStorage) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.entries)
}

// Save implements [Storage].
func (s *MemoryStorage) Save(id string, data Object) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries := make([]memoryEntry, 0, len(s.entries)+1)
	for _, entry := range s.entries {
		if entry.id != id {
			entries = append(entries, entry)
		}
	}
	entries = append(entries, memoryEntry{id: id, data: data})
	if extra := len(entries) - s.maxEntries; extra > 0 {
		entries = entries[extra:]
	}
	s.entries = entries
	return nil
}

// Get implements [Storage].
func (s *MemoryStorage) Get(id string) (Object, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, entry := range s.entries {
		if entry.id == id {
			return entry.data, nil
		}
	}
	return Object{}, nil
}

// Find implements [Storage].
func (s *MemoryStorage) Find(filters map[string]string, max, offset int) ([]Object, error) {
	utime, hasUtime, filters := splitUtime(filters)
	s.mu.Lock()
	defer s.mu.Unlock()
	results := []Object{}
	for i := len(s.entries) - 1; i >= 0 && len(results) < max; i-- {
		meta, ok := metaOf(s.entries[i].data)
		if !ok {
			continue
		}
		if t, _ := metaUtime(meta); hasUtime && t <= utime {
			continue
		}
		if !matchesFilters(meta, filters) {
			continue
		}
		if offset > 0 {
			offset--
			continue
		}
		results = append(results, meta)
	}
	return results, nil
}

// Clear implements [Storage].
func (s *MemoryStorage) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = nil
	return nil
}

// Prune implements [Storage].
func (s *MemoryStorage) Prune(maxAge time.Duration) error {
	cutoff := unixSeconds(time.Now().Add(-maxAge))
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := make([]memoryEntry, 0, len(s.entries))
	for _, entry := range s.entries {
		meta, _ := metaOf(entry.data)
		if t, ok := metaUtime(meta); !ok || t > cutoff {
			kept = append(kept, entry)
		}
	}
	s.entries = kept
	return nil
}
