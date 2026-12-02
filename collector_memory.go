package debugbar

import "sync"

// MemoryCollector collects info about memory usage.
//
// See [CurrentMemoryUsage] and [PeakMemoryUsage] for what is measured.
type MemoryCollector struct {
	CollectorBase

	mu          sync.Mutex
	memoryStart int64
	peakUsage   int64
	precision   int
}

// NewMemoryCollector creates a memory collector.
func NewMemoryCollector() *MemoryCollector {
	return &MemoryCollector{}
}

// SetPrecision sets the number of decimals shown in the formatted usage.
func (c *MemoryCollector) SetPrecision(precision int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.precision = precision
}

// ResetMemoryBaseline reports usage relative to the current usage from now
// on. Call it at the start of a request on a long-running server.
func (c *MemoryCollector) ResetMemoryBaseline() {
	ResetPeakMemoryUsage()
	current := CurrentMemoryUsage()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.memoryStart = current
	c.peakUsage = current
}

// PeakUsage returns the peak usage relative to the baseline, in bytes.
func (c *MemoryCollector) PeakUsage() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return max(c.peakUsage-c.memoryStart, 0)
}

// UpdatePeakUsage samples the memory usage.
func (c *MemoryCollector) UpdatePeakUsage() {
	peak := PeakMemoryUsage()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.peakUsage = peak
}

// Name implements [DataCollector].
func (c *MemoryCollector) Name() string {
	return "memory"
}

// Collect implements [DataCollector].
func (c *MemoryCollector) Collect() any {
	c.UpdatePeakUsage()
	peak := c.PeakUsage()
	c.mu.Lock()
	precision := c.precision
	c.mu.Unlock()
	return Object{
		{Key: "peak_usage", Value: peak},
		{Key: "peak_usage_str", Value: FormatBytes(peak, precision)},
	}
}

// Widgets implements [Renderable].
func (c *MemoryCollector) Widgets() []Widget {
	return []Widget{{Name: "memory", Options: Object{
		{Key: "icon", Value: "server-cog"},
		{Key: "tooltip", Value: "Memory Usage"},
		{Key: "map", Value: "memory.peak_usage_str"},
		{Key: "default", Value: "'0B'"},
	}}}
}
