package debugbar

import (
	"runtime/metrics"
	"sync/atomic"
)

const heapObjectsMetric = "/memory/classes/heap/objects:bytes"

var peakMemory atomic.Int64

// CurrentMemoryUsage returns the number of bytes occupied by live heap
// objects and by dead ones the garbage collector has not freed yet.
//
// The figure covers the whole process, so on a server handling requests
// concurrently it includes allocations made by other requests.
func CurrentMemoryUsage() int64 {
	sample := []metrics.Sample{{Name: heapObjectsMetric}}
	metrics.Read(sample)
	if sample[0].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	current := int64(sample[0].Value.Uint64())
	for {
		peak := peakMemory.Load()
		if current <= peak || peakMemory.CompareAndSwap(peak, current) {
			return current
		}
	}
}

// PeakMemoryUsage returns the highest usage seen since the start or the last
// [ResetPeakMemoryUsage].
//
// The Go runtime does not track a peak, so this is the highest value
// observed whenever the debug bar sampled the usage: at the start of a
// request, around measures and queries, and when collecting.
func PeakMemoryUsage() int64 {
	CurrentMemoryUsage()
	return peakMemory.Load()
}

// ResetPeakMemoryUsage resets the peak to the current usage.
func ResetPeakMemoryUsage() {
	peakMemory.Store(0)
	CurrentMemoryUsage()
}
