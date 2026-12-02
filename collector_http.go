package debugbar

import (
	"sync"
	"time"
)

// HTTPCollector collects outgoing HTTP requests.
type HTTPCollector struct {
	CollectorBase
	name string

	mu       sync.Mutex
	requests []Object
}

// NewHTTPCollector creates a collector for outgoing HTTP requests. An empty
// name selects the default, "http".
func NewHTTPCollector(name string) *HTTPCollector {
	if name == "" {
		name = "http"
	}
	return &HTTPCollector{name: name}
}

// AddRequest adds a request. A status of zero and a duration of zero or
// less mean unknown. details (a map, an [Object], a struct or nil) can hold
// anything worth showing, such as headers or the response.
func (c *HTTPCollector) AddRequest(method, url string, status int, duration time.Duration, details any) {
	formatter := c.Formatter()
	masked, _ := c.MaskedKeys().Hide(toObject(details)).(Object)
	formatted := make(Object, len(masked))
	for i, m := range masked {
		formatted[i] = Member{Key: m.Key, Value: formatter.FormatVar(m.Value)}
	}
	var statusValue, durationValue any
	if status != 0 {
		statusValue = status
	}
	if duration > 0 {
		durationValue = FormatDuration(duration.Seconds())
	} else {
		duration = 0
	}
	request := Object{
		{Key: "method", Value: method},
		{Key: "url", Value: url},
		{Key: "status", Value: statusValue},
		{Key: "duration", Value: durationValue},
		{Key: "details", Value: formatted},
		{Key: "details_html", Value: false},
	}
	c.mu.Lock()
	c.requests = append(c.requests, request)
	c.mu.Unlock()

	end := time.Now()
	c.addTimeMeasure(c.name, method+" "+url, end.Add(-duration), end, "")
}

// Name implements [DataCollector].
func (c *HTTPCollector) Name() string {
	return c.name
}

// Collect implements [DataCollector].
func (c *HTTPCollector) Collect() any {
	c.mu.Lock()
	requests := append([]Object(nil), c.requests...)
	c.mu.Unlock()
	return Object{
		{Key: "nb_requests", Value: len(requests)},
		{Key: "requests", Value: requests},
	}
}

// Widgets implements [Renderable].
func (c *HTTPCollector) Widgets() []Widget {
	return []Widget{
		{Name: c.name, Options: Object{
			{Key: "icon", Value: "mobiledata"},
			{Key: "widget", Value: "PhpDebugBar.Widgets.HttpWidget"},
			{Key: "map", Value: c.name + ".requests"},
			{Key: "default", Value: "[]"},
		}},
		{Name: c.name + ":badge", Options: Object{
			{Key: "map", Value: c.name + ".nb_requests"},
			{Key: "default", Value: 0},
		}},
	}
}

// Assets implements [AssetProvider].
func (c *HTTPCollector) Assets() *Assets {
	return &Assets{JS: []string{"widgets/http/widget.js"}}
}

// Reset implements [Resettable].
func (c *HTTPCollector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests = nil
}
