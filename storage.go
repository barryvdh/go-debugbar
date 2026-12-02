package debugbar

import (
	"crypto/rand"
	"strconv"
	"sync"
	"time"
)

// Storage is a backend that persists collected data. It is used to open
// previous requests and to load data for AJAX requests and redirects.
// Implementations must be safe for concurrent use and must not modify the
// data they are given.
type Storage interface {
	// Save saves collected data.
	Save(id string, data Object) error
	// Get returns the collected data with the given id, or an empty object.
	Get(id string) (Object, error)
	// Find returns the metadata of saved datasets, newest first. Filters
	// are matched against the "__meta" of each dataset; values may contain
	// glob wildcards. The "utime" filter selects datasets newer than the
	// given unix timestamp.
	Find(filters map[string]string, max, offset int) ([]Object, error)
	// Clear deletes all saved data.
	Clear() error
	// Prune deletes data older than maxAge.
	Prune(maxAge time.Duration) error
}

// autoPrune decides when a storage prunes old data while saving.
type autoPrune struct {
	mu          sync.Mutex
	configured  bool
	maxAge      time.Duration
	probability int
}

func (a *autoPrune) settings() (time.Duration, int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.configured {
		return 24 * time.Hour, 5
	}
	return a.maxAge, a.probability
}

func (a *autoPrune) set(maxAge time.Duration, probability int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.maxAge, a.probability, a.configured = maxAge, min(max(probability, 1), 100), true
}

// roll reports whether pruning should run now, and with which lifetime.
func (a *autoPrune) roll() (time.Duration, bool) {
	maxAge, probability := a.settings()
	if maxAge <= 0 {
		return 0, false
	}
	var b [2]byte
	_, _ = rand.Read(b[:])
	return maxAge, (int(b[0])|int(b[1])<<8)%100 < probability
}

// splitUtime splits the "utime" filter off the others.
func splitUtime(filters map[string]string) (utime float64, hasUtime bool, rest map[string]string) {
	rest = make(map[string]string, len(filters))
	for key, value := range filters {
		if key != "utime" {
			rest[key] = value
			continue
		}
		if t, err := strconv.ParseFloat(value, 64); err == nil && t != 0 {
			utime, hasUtime = t, true
		}
	}
	return utime, hasUtime, rest
}

// matchesFilters checks the metadata of a dataset against glob filters.
func matchesFilters(meta Object, filters map[string]string) bool {
	for key, pattern := range filters {
		switch v := meta.Get(key).(type) {
		case nil:
			return false
		case string:
			if !fnmatch(pattern, v) {
				return false
			}
		default:
			if !fnmatch(pattern, encodeString(v)) {
				return false
			}
		}
	}
	return true
}

func metaOf(data Object) (Object, bool) {
	meta, ok := data.Get("__meta").(Object)
	return meta, ok
}

func metaUtime(meta Object) (float64, bool) {
	return toFloat(meta.Get("utime"))
}
