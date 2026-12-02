package debugbar

import "sync"

// RequestDataCollector collects info about the current request.
//
// A Go application has no global request state, so the framework integration
// (or your own code) fills this collector through [RequestDataCollector.Set].
type RequestDataCollector struct {
	CollectorBase

	mu               sync.Mutex
	data             Object
	showURIIndicator bool
}

// NewRequestDataCollector creates a request collector that masks cookies
// and API keys.
func NewRequestDataCollector() *RequestDataCollector {
	c := &RequestDataCollector{}
	c.AddMaskedKeys("cookie", "set-cookie", "x-api-key")
	return c
}

// Set sets one section of the request data, e.g. "uri", "query", "headers"
// or "cookies".
func (c *RequestDataCollector) Set(key string, value any) {
	value = ToValue(value)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data.Set(key, value)
}

// SetData replaces all request data with a map, an [Object] or a struct.
func (c *RequestDataCollector) SetData(data any) {
	obj := toObject(data)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = obj
}

// SetShowURIIndicator shows the request URI as an indicator in the bar.
func (c *RequestDataCollector) SetShowURIIndicator(show bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.showURIIndicator = show
}

// HideKeys hides the values of the given keys.
func (c *RequestDataCollector) HideKeys(keys ...string) {
	c.AddMaskedKeys(keys...)
}

// Name implements [DataCollector].
func (c *RequestDataCollector) Name() string {
	return "request"
}

// Collect implements [DataCollector].
func (c *RequestDataCollector) Collect() any {
	c.mu.Lock()
	data := append(Object(nil), c.data...)
	c.mu.Unlock()
	return Object{
		{Key: "data", Value: maskAndFormat(&c.CollectorBase, data)},
		{Key: "tooltip", Value: nil},
		{Key: "badge", Value: nil},
	}
}

// maskAndFormat hides sensitive keys and formats every top-level value.
func maskAndFormat(base *CollectorBase, data Object) Object {
	formatter := base.Formatter()
	masked, _ := base.MaskedKeys().Hide(data).(Object)
	out := make(Object, len(masked))
	for i, m := range masked {
		out[i] = Member{Key: m.Key, Value: formatter.FormatVar(m.Value)}
	}
	return out
}

// Widgets implements [Renderable].
func (c *RequestDataCollector) Widgets() []Widget {
	widgets := []Widget{
		{Name: "request", Options: Object{
			{Key: "icon", Value: "arrows-left-right"},
			{Key: "widget", Value: variableListWidget(c.Formatter())},
			{Key: "map", Value: "request.data"},
			{Key: "default", Value: "{}"},
		}},
		{Name: "request:badge", Options: Object{
			{Key: "map", Value: "request.badge"},
			{Key: "default", Value: "null"},
		}},
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.showURIIndicator {
		widgets = append(widgets,
			Widget{Name: "request_uri", Options: Object{
				{Key: "icon", Value: "share-3"},
				{Key: "map", Value: "request.data.uri"},
				{Key: "link", Value: "request"},
				{Key: "default", Value: ""},
			}},
			Widget{Name: "request_uri:tooltip", Options: Object{
				{Key: "map", Value: "request.tooltip"},
				{Key: "default", Value: "{}"},
			}},
		)
	}
	return widgets
}

// Reset implements [Resettable].
func (c *RequestDataCollector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = nil
}
