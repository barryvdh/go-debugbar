package debugbar

import (
	"fmt"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type startedMeasure struct {
	name      string
	label     string
	start     time.Time
	memory    int64
	hasMemory bool
	collector string
	group     string
}

type measure struct {
	// mergeKey identifies measures that are merged; empty when merging is off.
	mergeKey string
	start    time.Time
	end      time.Time
	data     Object
}

// TimeDataCollector collects the request duration and provides a way to log
// the duration of any operation on a timeline.
type TimeDataCollector struct {
	CollectorBase

	mu            sync.Mutex
	requestStart  time.Time
	requestEnd    time.Time
	started       []startedMeasure
	measures      []*measure
	memoryMeasure bool
	mergeMeasures bool
}

var closureID atomic.Uint64

// NewTimeDataCollector creates the collector; the request starts now.
func NewTimeDataCollector() *TimeDataCollector {
	return &TimeDataCollector{requestStart: time.Now()}
}

// SetRequestStartTime sets when the request started. The zero time means now.
func (c *TimeDataCollector) SetRequestStartTime(start time.Time) {
	if start.IsZero() {
		start = time.Now()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requestStart = start
}

// ShowMemoryUsage shows the change in memory usage per measure.
func (c *TimeDataCollector) ShowMemoryUsage() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.memoryMeasure = true
}

// MergeRepeatedMeasures merges measures with the same label, params, group
// and collector into one row.
func (c *TimeDataCollector) MergeRepeatedMeasures() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mergeMeasures = true
}

// StartMeasure starts a measure. An empty label defaults to the name.
func (c *TimeDataCollector) StartMeasure(name, label string) {
	c.StartMeasureIn(name, label, "", "")
}

// StartMeasureIn starts a measure attributed to a collector and group.
func (c *TimeDataCollector) StartMeasureIn(name, label, collector, group string) {
	if label == "" {
		label = name
	}
	started := startedMeasure{name: name, label: label, start: time.Now(), collector: collector, group: group}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.removeStarted(name)
	if c.memoryMeasure {
		started.memory, started.hasMemory = CurrentMemoryUsage(), true
	}
	c.started = append(c.started, started)
}

func (c *TimeDataCollector) removeStarted(name string) (startedMeasure, bool) {
	for i, s := range c.started {
		if s.name == name {
			c.started = append(c.started[:i:i], c.started[i+1:]...)
			return s, true
		}
	}
	return startedMeasure{}, false
}

// HasStartedMeasure reports whether a measure was started and not stopped yet.
func (c *TimeDataCollector) HasStartedMeasure(name string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.started {
		if s.name == name {
			return true
		}
	}
	return false
}

// StopMeasure stops a measure. It fails when the measure was not started.
func (c *TimeDataCollector) StopMeasure(name string) error {
	return c.StopMeasureWith(name, nil)
}

// StopMeasureWith stops a measure, attaching params (a map, an [Object] or
// a struct) that are shown in the timeline.
func (c *TimeDataCollector) StopMeasureWith(name string, params any) error {
	end := time.Now()
	c.mu.Lock()
	started, ok := c.removeStarted(name)
	c.mu.Unlock()
	if !ok {
		return fmt.Errorf("Failed stopping measure '%s' because it hasn't been started", name)
	}
	var memory int64
	if started.hasMemory {
		memory = CurrentMemoryUsage() - started.memory
	}
	c.pushMeasure(started.label, started.start, end, params, started.collector, started.group, memory)
	return nil
}

// AddMeasure adds a measure. A zero start means now and a zero end means the
// measure has no duration. Params are a map, an [Object], a struct or nil;
// collector and group may be empty.
func (c *TimeDataCollector) AddMeasure(label string, start, end time.Time, params any, collector, group string) {
	if start.IsZero() {
		start = time.Now()
	}
	if end.IsZero() {
		end = start
	}
	c.pushMeasure(label, start, end, params, collector, group, 0)
}

func (c *TimeDataCollector) pushMeasure(label string, start, end time.Time, paramData any, collector, group string, memory int64) {
	formatter := c.Formatter()
	params := toObject(paramData)

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.memoryMeasure {
		memory = 0
	}
	mergeKey := ""
	if c.mergeMeasures {
		mergeKey = hashHex([]byte(label + "-" + encodeString(params) + "-" + group + "-" + collector))
	}
	duration := end.Sub(start).Seconds()
	relativeStart := start.Sub(c.requestStart).Seconds()

	if mergeKey != "" {
		for _, old := range c.measures {
			if old.mergeKey != mergeKey {
				continue
			}
			values, _ := old.data.Get("values").([]any)
			if values == nil {
				values = []any{Object{
					{Key: "relative_start", Value: old.data.Get("relative_start")},
					{Key: "duration", Value: old.data.Get("duration")},
				}}
			}
			old.data.Set("values", append(values, Object{
				{Key: "relative_start", Value: relativeStart},
				{Key: "duration", Value: duration},
			}))
			if start.Before(old.start) {
				old.start = start
			}
			if end.After(old.end) {
				old.end = end
			}
			oldMemory, _ := toInt(old.data.Get("memory"))
			oldDuration, _ := toFloat(old.data.Get("duration"))
			old.data.Set("start", unixSeconds(old.start))
			old.data.Set("end", unixSeconds(old.end))
			old.data.Set("memory", oldMemory+memory)
			old.data.Set("memory_str", FormatBytes(oldMemory+memory, 2))
			old.data.Set("duration", oldDuration+duration)
			old.data.Set("duration_str", FormatDuration(oldDuration+duration))
			return
		}
	}

	formatted := make(Object, len(params))
	for i, m := range params {
		formatted[i] = Member{Key: m.Key, Value: formatter.FormatVar(m.Value)}
	}
	c.measures = append(c.measures, &measure{
		mergeKey: mergeKey,
		start:    start,
		end:      end,
		data: Object{
			{Key: "label", Value: label},
			{Key: "start", Value: unixSeconds(start)},
			{Key: "relative_start", Value: relativeStart},
			{Key: "end", Value: unixSeconds(end)},
			{Key: "relative_end", Value: end.Sub(c.requestStart).Seconds()},
			{Key: "duration", Value: duration},
			{Key: "duration_str", Value: FormatDuration(duration)},
			{Key: "memory", Value: memory},
			{Key: "memory_str", Value: FormatBytes(memory, 2)},
			{Key: "params", Value: formatted},
			{Key: "params_html", Value: false},
			{Key: "collector", Value: nullable(collector)},
			{Key: "group", Value: nullable(group)},
		},
	})
}

// Measure measures the execution of fn.
func (c *TimeDataCollector) Measure(label string, fn func()) {
	c.MeasureIn(label, "", "", fn)
}

// MeasureIn measures the execution of fn, attributed to a collector and group.
func (c *TimeDataCollector) MeasureIn(label, collector, group string, fn func()) {
	name := "#" + strconv.FormatUint(closureID.Add(1), 10)
	c.StartMeasureIn(name, label, collector, group)
	defer func() { _ = c.StopMeasure(name) }()
	fn()
}

// Measures returns all finished measures.
func (c *TimeDataCollector) Measures() []Object {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.measureData()
}

func (c *TimeDataCollector) measureData() []Object {
	out := make([]Object, len(c.measures))
	for i, m := range c.measures {
		out[i] = append(Object(nil), m.data...)
	}
	return out
}

// RequestStartTime returns when the request started.
func (c *TimeDataCollector) RequestStartTime() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.requestStart
}

// RequestEndTime returns when the data was collected; it is the zero time
// until then.
func (c *TimeDataCollector) RequestEndTime() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.requestEnd
}

// RequestDuration returns the duration of the request so far, or until it
// was collected.
func (c *TimeDataCollector) RequestDuration() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.requestEnd.IsZero() {
		return time.Since(c.requestStart)
	}
	return c.requestEnd.Sub(c.requestStart)
}

// Name implements [DataCollector].
func (c *TimeDataCollector) Name() string {
	return "time"
}

// Collect implements [DataCollector]. Measures that are still running are
// stopped.
func (c *TimeDataCollector) Collect() any {
	end := time.Now()
	c.mu.Lock()
	c.requestEnd = end
	pending := make([]string, len(c.started))
	for i, s := range c.started {
		pending[i] = s.name
	}
	c.mu.Unlock()
	for _, name := range pending {
		_ = c.StopMeasure(name)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	sort.SliceStable(c.measures, func(i, j int) bool {
		return c.measures[i].start.Before(c.measures[j].start)
	})
	duration := end.Sub(c.requestStart).Seconds()
	return Object{
		{Key: "count", Value: len(c.measures)},
		{Key: "start", Value: unixSeconds(c.requestStart)},
		{Key: "end", Value: unixSeconds(end)},
		{Key: "duration", Value: duration},
		{Key: "duration_str", Value: FormatDuration(duration)},
		{Key: "measures", Value: c.measureData()},
	}
}

// Widgets implements [Renderable].
func (c *TimeDataCollector) Widgets() []Widget {
	return []Widget{
		{Name: "time", Options: Object{
			{Key: "icon", Value: "clock"},
			{Key: "tooltip", Value: "Request Duration"},
			{Key: "map", Value: "time.duration_str"},
			{Key: "link", Value: "timeline"},
			{Key: "default", Value: "'0ms'"},
		}},
		{Name: "timeline", Options: Object{
			{Key: "icon", Value: "chart-infographic"},
			{Key: "widget", Value: "PhpDebugBar.Widgets.TimelineWidget"},
			{Key: "map", Value: "time"},
			{Key: "default", Value: "{}"},
		}},
	}
}

// Reset implements [Resettable].
func (c *TimeDataCollector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.measures = nil
	c.started = nil
	c.requestStart = time.Now()
	c.requestEnd = time.Time{}
}

// CollectsLate implements [LateCollector]: the timeline runs last, to catch
// measures the other collectors add while collecting.
func (c *TimeDataCollector) CollectsLate() bool {
	return true
}
