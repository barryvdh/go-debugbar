package debugbar

import (
	"cmp"
	"sort"
	"sync"
)

// Sort selects how an [AggregatedCollector] sorts its data.
type Sort struct {
	values   bool
	property string
}

var (
	// SortNone keeps the data in the order of the collectors.
	SortNone = Sort{}
	// SortValues sorts the values themselves.
	SortValues = Sort{values: true}
)

// SortBy sorts by a property of each item.
func SortBy(property string) Sort {
	return Sort{property: property}
}

// AggregatedCollector aggregates data from multiple collectors into one.
//
//	aggregated := debugbar.NewAggregatedCollector("all_messages", "messages", debugbar.SortBy("time"))
//	aggregated.AddCollector(debugbar.NewMessagesCollector("mails"))
//	aggregated.AddCollector(debugbar.NewMessagesCollector("logs"))
type AggregatedCollector struct {
	name string

	mu            sync.Mutex
	mergeProperty string
	sort          Sort
	collectors    []DataCollector
}

// NewAggregatedCollector creates an aggregated collector. mergeProperty
// selects the property of each collector's data to merge; when empty the
// data itself is merged.
func NewAggregatedCollector(name, mergeProperty string, sort Sort) *AggregatedCollector {
	return &AggregatedCollector{name: name, mergeProperty: mergeProperty, sort: sort}
}

// AddCollector adds a collector, replacing an earlier one with the same name.
func (c *AggregatedCollector) AddCollector(collector DataCollector) {
	c.mu.Lock()
	defer c.mu.Unlock()
	name := collector.Name()
	kept := make([]DataCollector, 0, len(c.collectors)+1)
	for _, existing := range c.collectors {
		if existing.Name() != name {
			kept = append(kept, existing)
		}
	}
	c.collectors = append(kept, collector)
}

// Collectors returns the aggregated collectors.
func (c *AggregatedCollector) Collectors() []DataCollector {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]DataCollector(nil), c.collectors...)
}

// Collector returns an aggregated collector by name.
func (c *AggregatedCollector) Collector(name string) (DataCollector, bool) {
	for _, collector := range c.Collectors() {
		if collector.Name() == name {
			return collector, true
		}
	}
	return nil, false
}

// SetMergeProperty sets the property of each collector's data to merge.
func (c *AggregatedCollector) SetMergeProperty(property string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mergeProperty = property
}

// SetSort sets how the merged data is sorted.
func (c *AggregatedCollector) SetSort(sort Sort) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sort = sort
}

func compareValues(a, b any) int {
	if x, ok := toFloat(a); ok {
		if y, ok := toFloat(b); ok {
			return cmp.Compare(x, y)
		}
	}
	switch x := a.(type) {
	case string:
		if y, ok := b.(string); ok {
			return cmp.Compare(x, y)
		}
	case bool:
		if y, ok := b.(bool); ok && x != y {
			if y {
				return -1
			}
			return 1
		}
	}
	return cmp.Compare(encodeString(a), encodeString(b))
}

// Name implements [DataCollector].
func (c *AggregatedCollector) Name() string {
	return c.name
}

// Collect implements [DataCollector].
func (c *AggregatedCollector) Collect() any {
	c.mu.Lock()
	collectors := append([]DataCollector(nil), c.collectors...)
	mergeProperty, order := c.mergeProperty, c.sort
	c.mu.Unlock()

	items := []any{}
	merged := Object{}
	for _, collector := range collectors {
		data := ToValue(collector.Collect())
		if mergeProperty != "" {
			data = Dig(data, mergeProperty)
		}
		switch v := data.(type) {
		case nil:
		case []any:
			items = append(items, v...)
		case Object:
			for _, m := range v {
				merged.Set(m.Key, m.Value)
			}
		default:
			items = append(items, v)
		}
	}
	if len(items) == 0 && len(merged) > 0 && order == SortNone {
		return merged
	}
	for _, m := range merged {
		items = append(items, m.Value)
	}
	switch {
	case order.values:
		sort.SliceStable(items, func(i, j int) bool {
			return compareValues(items[i], items[j]) < 0
		})
	case order.property != "":
		sort.SliceStable(items, func(i, j int) bool {
			return compareValues(Dig(items[i], order.property), Dig(items[j], order.property)) < 0
		})
	}
	return items
}

// Reset implements [Resettable]: it resets the aggregated collectors.
func (c *AggregatedCollector) Reset() {
	for _, collector := range c.Collectors() {
		if resettable, ok := collector.(Resettable); ok {
			resettable.Reset()
		}
	}
}
