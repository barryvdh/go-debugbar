package debugbar

import "sync"

// ConfigCollector collects a set of key/value pairs, such as the
// application configuration.
type ConfigCollector struct {
	CollectorBase
	name string

	mu   sync.Mutex
	data Object
}

// NewConfigCollector creates a config collector holding data: a map, an
// [Object], a struct or nil. An empty name selects the default, "config".
func NewConfigCollector(name string, data any) *ConfigCollector {
	if name == "" {
		name = "config"
	}
	return &ConfigCollector{name: name, data: toObject(data)}
}

// SetData replaces the data.
func (c *ConfigCollector) SetData(data any) {
	obj := toObject(data)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = obj
}

// Name implements [DataCollector].
func (c *ConfigCollector) Name() string {
	return c.name
}

// Collect implements [DataCollector].
func (c *ConfigCollector) Collect() any {
	c.mu.Lock()
	data := append(Object(nil), c.data...)
	c.mu.Unlock()
	return maskAndFormat(&c.CollectorBase, data)
}

// Widgets implements [Renderable].
func (c *ConfigCollector) Widgets() []Widget {
	return []Widget{{Name: c.name, Options: Object{
		{Key: "icon", Value: "adjustments"},
		{Key: "widget", Value: variableListWidget(c.Formatter())},
		{Key: "map", Value: c.name},
		{Key: "default", Value: "{}"},
	}}}
}

// Reset implements [Resettable].
func (c *ConfigCollector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data = nil
}
