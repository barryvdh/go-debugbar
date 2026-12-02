package debugbar

import (
	"fmt"
	"sort"
	"sync"
)

type keyCount struct {
	key   string
	count int
}

type classCount struct {
	class  string
	counts []keyCount
}

func bump(list []keyCount, key string, count int) []keyCount {
	for i := range list {
		if list[i].key == key {
			list[i].count += count
			return list
		}
	}
	return append(list, keyCount{key, count})
}

func countsObject(list []keyCount) Object {
	out := make(Object, len(list))
	for i, kc := range list {
		out[i] = Member{Key: kc.key, Value: kc.count}
	}
	return out
}

// ObjectCountCollector counts occurrences of things by type, e.g. models
// loaded or events fired.
type ObjectCountCollector struct {
	name string
	icon string

	mu             sync.Mutex
	count          int
	list           []classCount
	summary        []keyCount
	collectSummary bool
	keyMap         any
}

// NewObjectCountCollector creates a counter. An empty name selects the
// default, "counter", and an empty icon "box".
func NewObjectCountCollector(name, icon string) *ObjectCountCollector {
	if name == "" {
		name = "counter"
	}
	if icon == "" {
		icon = "box"
	}
	return &ObjectCountCollector{name: name, icon: icon, keyMap: Object{{Key: "value", Value: "Count"}}}
}

// SetKeyMap sets the columns to show: either a list of keys or an object of
// key to label.
func (c *ObjectCountCollector) SetKeyMap(keyMap any) {
	keyMap = ToValue(keyMap)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.keyMap = keyMap
}

// CollectCountSummary shows totals per key as badges.
func (c *ObjectCountCollector) CollectCountSummary(enable bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.collectSummary = enable
}

// Count counts a type by name, under the default "value" key.
func (c *ObjectCountCollector) Count(class string) {
	c.CountClass(class, 1, "value")
}

// CountType counts the Go type of v under the default "value" key.
func (c *ObjectCountCollector) CountType(v any) {
	c.CountClass(fmt.Sprintf("%T", v), 1, "value")
}

// CountClass adds count to the given key of a type.
func (c *ObjectCountCollector) CountClass(class string, count int, key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.collectSummary {
		c.summary = bump(c.summary, key, count)
	}
	pos := -1
	for i := range c.list {
		if c.list[i].class == class {
			pos = i
			break
		}
	}
	if pos < 0 {
		c.list = append(c.list, classCount{class: class})
		pos = len(c.list) - 1
	}
	c.list[pos].counts = bump(c.list[pos].counts, key, count)
	c.count += count
}

// Name implements [DataCollector].
func (c *ObjectCountCollector) Name() string {
	return c.name
}

// Collect implements [DataCollector]. Types are sorted by their total count,
// highest first.
func (c *ObjectCountCollector) Collect() any {
	c.mu.Lock()
	defer c.mu.Unlock()
	total := func(cc classCount) (sum int) {
		for _, kc := range cc.counts {
			sum += kc.count
		}
		return sum
	}
	sort.SliceStable(c.list, func(i, j int) bool {
		return total(c.list[i]) > total(c.list[j])
	})
	data := make(Object, len(c.list))
	for i, cc := range c.list {
		data[i] = Member{Key: cc.class, Value: countsObject(cc.counts)}
	}
	out := Object{
		{Key: "data", Value: data},
		{Key: "count", Value: c.count},
		{Key: "key_map", Value: c.keyMap},
		{Key: "is_counter", Value: true},
	}
	if c.collectSummary {
		out.Set("badges", countsObject(c.summary))
	}
	return out
}

// Widgets implements [Renderable].
func (c *ObjectCountCollector) Widgets() []Widget {
	return []Widget{
		{Name: c.name, Options: Object{
			{Key: "icon", Value: c.icon},
			{Key: "widget", Value: "PhpDebugBar.Widgets.TableVariableListWidget"},
			{Key: "map", Value: c.name},
			{Key: "default", Value: "{}"},
		}},
		{Name: c.name + ":badge", Options: Object{
			{Key: "map", Value: c.name + ".count"},
			{Key: "default", Value: 0},
		}},
	}
}

// Reset implements [Resettable].
func (c *ObjectCountCollector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list = nil
	c.summary = nil
	c.count = 0
}
