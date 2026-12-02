package debugbar

import (
	"strconv"
	"strings"
	"sync"
	"time"
)

// CollectData selects what to collect of the data passed to templates.
type CollectData int

const (
	// CollectValues collects the (shallowly formatted) values.
	CollectValues CollectData = iota
	// CollectKeys collects only the names.
	CollectKeys
	// CollectNothing collects nothing.
	CollectNothing
)

// TemplateGrouping selects when repeated templates are grouped into one
// row: when more than this many templates were rendered.
type TemplateGrouping int

const (
	// GroupAlways always groups repeated templates.
	GroupAlways TemplateGrouping = 0
	// GroupNever shows every rendered template on its own row.
	GroupNever TemplateGrouping = -1
)

// GroupAbove groups repeated templates when more than n were rendered.
func GroupAbove(n int) TemplateGrouping {
	return TemplateGrouping(max(n, 0))
}

// TemplateCollector collects rendered templates.
type TemplateCollector struct {
	CollectorBase
	collectData  CollectData
	excludePaths []string
	grouping     TemplateGrouping

	mu        sync.Mutex
	templates []Object
}

// NewTemplateCollector creates a template collector that collects the
// template data and always groups repeated templates.
func NewTemplateCollector() *TemplateCollector {
	return NewTemplateCollectorWith(CollectValues, nil, GroupAlways)
}

// NewTemplateCollectorWith creates a template collector. Templates whose
// path contains one of excludePaths are ignored.
func NewTemplateCollectorWith(collectData CollectData, excludePaths []string, grouping TemplateGrouping) *TemplateCollector {
	return &TemplateCollector{
		collectData:  collectData,
		excludePaths: append([]string(nil), excludePaths...),
		grouping:     grouping,
	}
}

// AddTemplate adds a rendered template. data is what was passed to the
// template (a map, an [Object], a struct or nil); templateType and path may
// be empty.
func (c *TemplateCollector) AddTemplate(name string, data any, templateType, path string) {
	if path != "" {
		normalized := strings.ReplaceAll(path, `\`, "/")
		for _, exclude := range c.excludePaths {
			if strings.Contains(normalized, exclude) {
				return
			}
		}
	}
	formatter := c.Formatter()
	values := toObject(data)
	hash := templateType + path + name

	var params, paramCount any
	switch c.collectData {
	case CollectKeys:
		hash += strings.Join(values.Keys(), "")
		keys := make([]any, len(values))
		for i, m := range values {
			keys[i] = m.Key
		}
		params, paramCount = keys, len(values)
	case CollectValues:
		hash += strings.Join(values.Keys(), "")
		formatted := make(Object, len(values))
		for i, m := range values {
			formatted[i] = Member{Key: m.Key, Value: formatter.FormatVarShallow(m.Value)}
		}
		params, paramCount = formatted, len(values)
	default:
		params = []any{}
	}

	start := time.Now()
	template := Object{
		{Key: "name", Value: name},
		{Key: "param_count", Value: paramCount},
		{Key: "params", Value: params},
		{Key: "params_html", Value: false},
		{Key: "start", Value: unixSeconds(start)},
		{Key: "type", Value: nullable(templateType)},
		{Key: "hash", Value: hash},
	}
	if path != "" {
		if link, ok := c.EditorLinks().Link(path, 0); ok {
			template.Set("xdebug_link", link)
		}
	}
	c.addTimeMeasure("templates", name, start, time.Time{}, "")
	c.mu.Lock()
	defer c.mu.Unlock()
	c.templates = append(c.templates, template)
}

// Name implements [DataCollector].
func (c *TemplateCollector) Name() string {
	return "templates"
}

// Collect implements [DataCollector].
func (c *TemplateCollector) Collect() any {
	c.mu.Lock()
	all := append([]Object(nil), c.templates...)
	c.mu.Unlock()

	count := len(all)
	templates := all
	if c.grouping >= 0 && count > int(c.grouping) {
		templates = make([]Object, 0, count)
		index := map[string]int{}
		renders := []int{}
		for _, template := range all {
			hash, _ := template.Get("hash").(string)
			i, ok := index[hash]
			if !ok {
				i = len(templates)
				index[hash] = i
				entry := append(Object(nil), template...)
				entry.Set("render_count", 0)
				entry.Set("name_original", template.Get("name"))
				templates = append(templates, entry)
				renders = append(renders, 0)
			}
			renders[i]++
			original, _ := templates[i].Get("name_original").(string)
			templates[i].Set("render_count", renders[i])
			templates[i].Set("name", strconv.Itoa(renders[i])+"x "+original)
		}
	}
	return Object{
		{Key: "count", Value: count},
		{Key: "nb_templates", Value: count},
		{Key: "templates", Value: templates},
	}
}

// Widgets implements [Renderable].
func (c *TemplateCollector) Widgets() []Widget {
	return []Widget{
		{Name: "templates", Options: Object{
			{Key: "icon", Value: "file-code"},
			{Key: "widget", Value: "PhpDebugBar.Widgets.TemplatesWidget"},
			{Key: "map", Value: "templates"},
			{Key: "default", Value: "[]"},
		}},
		{Name: "templates:badge", Options: Object{
			{Key: "map", Value: "templates.nb_templates"},
			{Key: "default", Value: 0},
		}},
	}
}

// Assets implements [AssetProvider].
func (c *TemplateCollector) Assets() *Assets {
	return &Assets{
		CSS: []string{"widgets/templates/widget.css"},
		JS:  []string{"widgets/templates/widget.js"},
	}
}

// Reset implements [Resettable].
func (c *TemplateCollector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.templates = nil
}
