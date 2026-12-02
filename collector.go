package debugbar

import (
	"slices"
	"sync"
	"time"
)

// DataCollector gathers information during a request.
//
// Collectors are shared between the application and the debug bar, so
// implementations must be safe for concurrent use. A collector can implement
// [Renderable], [AssetProvider], [Resettable], [LateCollector] and
// [Configurable] to take part in more of the debug bar; embedding
// [CollectorBase] provides the last one.
type DataCollector interface {
	// Name returns the unique name of the collector.
	Name() string
	// Collect is called by the debug bar when data needs to be collected.
	// The result is converted with [ToValue].
	Collect() any
}

// Widget is a control (tab or indicator) a collector adds to the debug bar.
type Widget struct {
	Name string
	// Options of the control: icon, tooltip, widget, tab, indicator, map,
	// default, position, order, ...
	Options Object
}

// Renderable is implemented by collectors that show controls in the debug bar.
type Renderable interface {
	// Widgets returns the controls, in the order they are shown.
	Widgets() []Widget
}

// AssetProvider is implemented by collectors that need extra frontend assets.
type AssetProvider interface {
	Assets() *Assets
}

// Resettable is implemented by collectors that can be reused for another
// request.
type Resettable interface {
	// Reset clears the collected data.
	Reset()
}

// LateCollector is implemented by collectors that must run after all others,
// to catch what those add while collecting.
type LateCollector interface {
	CollectsLate() bool
}

// Configurable is implemented by collectors that carry the shared settings
// of a [CollectorBase].
type Configurable interface {
	Base() *CollectorBase
}

// Assets lists extra frontend assets needed by a collector or added to the
// renderer.
type Assets struct {
	// BasePath is the directory on disk the CSS and JS files are relative
	// to. When empty the files bundled with this package are used.
	BasePath string
	// BaseURL is the URL the CSS and JS files are relative to.
	BaseURL    string
	CSS        []string
	JS         []string
	InlineCSS  []string
	InlineJS   []string
	InlineHead []string
}

// CollectorBase holds the settings shared by most collectors: the data
// formatter, editor links, masked keys and an optional link to the timeline.
// Embed it in a collector to make that collector [Configurable]. The zero
// value is ready to use.
type CollectorBase struct {
	mu        sync.RWMutex
	formatter *DataFormatter
	links     EditorLinks
	masked    MaskedKeys
	time      *TimeDataCollector
}

// Base returns the receiver; it makes embedding types [Configurable].
func (b *CollectorBase) Base() *CollectorBase {
	return b
}

// Formatter returns the data formatter.
func (b *CollectorBase) Formatter() DataFormatter {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.formatter == nil {
		return NewDataFormatter(VarDumperJSON)
	}
	return *b.formatter
}

// SetFormatter sets the data formatter.
func (b *CollectorBase) SetFormatter(formatter DataFormatter) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.formatter = &formatter
}

// EditorLinks returns a copy of the editor link settings.
func (b *CollectorBase) EditorLinks() EditorLinks {
	b.mu.RLock()
	defer b.mu.RUnlock()
	links := b.links
	links.replacements = slices.Clone(links.replacements)
	return links
}

// ConfigureEditorLinks changes how links to source files are built.
func (b *CollectorBase) ConfigureEditorLinks(configure func(*EditorLinks)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	configure(&b.links)
}

// MaskedKeys returns a copy of the masked keys.
func (b *CollectorBase) MaskedKeys() MaskedKeys {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.masked.clone()
}

// AddMaskedKeys adds keys whose values are hidden. Keys are case-insensitive
// and may contain glob wildcards.
func (b *CollectorBase) AddMaskedKeys(keys ...string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.masked.Add(keys...)
}

// SetTimeCollector links a timeline so the collector's events show up as
// measures. Pass nil to remove the link.
func (b *CollectorBase) SetTimeCollector(time *TimeDataCollector) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.time = time
}

// TimeCollector returns the linked timeline, or nil.
func (b *CollectorBase) TimeCollector() *TimeDataCollector {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.time
}

// addTimeMeasure adds a measure to the linked timeline, if any. The group
// defaults to the capitalized collector name.
func (b *CollectorBase) addTimeMeasure(collector, label string, start, end time.Time, group string) {
	timeline := b.TimeCollector()
	if timeline == nil {
		return
	}
	if group == "" {
		group = ucfirst(collector)
	}
	timeline.AddMeasure(label, start, end, nil, collector, group)
}

// variableListWidget picks the widget that renders a list of variables for
// the given formatter.
func variableListWidget(formatter DataFormatter) string {
	if formatter.IsJSON() {
		return "PhpDebugBar.Widgets.JsonVariableListWidget"
	}
	return "PhpDebugBar.Widgets.VariableListWidget"
}
