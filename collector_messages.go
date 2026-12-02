package debugbar

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// MessagesAggregate is a source of messages that can be merged into a
// [MessagesCollector].
type MessagesAggregate interface {
	Name() string
	// Messages returns messages in the format produced by
	// [MessagesCollector.Messages].
	Messages() []Object
}

// MessagesCollector provides a way to log messages.
type MessagesCollector struct {
	CollectorBase
	name string

	mu          sync.Mutex
	messages    []Object
	aggregates  []MessagesAggregate
	collectFile bool
	callerSkip  int
}

// NewMessagesCollector creates a messages collector. An empty name selects
// the default, "messages".
func NewMessagesCollector(name string) *MessagesCollector {
	if name == "" {
		name = "messages"
	}
	return &MessagesCollector{name: name}
}

// CollectFileTrace links each message to the place in the source it was
// added from. It requires an editor to be configured on the debug bar.
func (c *MessagesCollector) CollectFileTrace(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.collectFile = enabled
}

// SetCallerSkip sets the number of extra stack frames to skip when looking
// for the place a message was added from. Use it when messages are added
// through a wrapper, such as a logger.
func (c *MessagesCollector) SetCallerSkip(skip int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.callerSkip = skip
}

// AddMessage adds a message with a label ("info", "warning", "error", ...).
// A string is shown as text; any other value is shown as an expandable tree.
func (c *MessagesCollector) AddMessage(message any, label string) {
	c.push(message, label, nil)
}

// AddMessageWithContext adds a message with context: a map, an [Object] or
// a struct. "{key}" placeholders in a text message are replaced by the
// matching context values.
func (c *MessagesCollector) AddMessageWithContext(message any, label string, context any) {
	c.push(message, label, context)
}

// AddLink adds a clickable link.
func (c *MessagesCollector) AddLink(text, url, label string) {
	c.push(messageLink{text: text, url: url}, label, nil)
}

// Log adds a message with a level and context, in the style of PSR-3. The
// context is a map, an [Object], a struct or nil.
func (c *MessagesCollector) Log(level string, message any, context any) {
	c.push(message, level, context)
}

// Emergency adds a message with the "emergency" label.
func (c *MessagesCollector) Emergency(message any) { c.push(message, "emergency", nil) }

// Alert adds a message with the "alert" label.
func (c *MessagesCollector) Alert(message any) { c.push(message, "alert", nil) }

// Critical adds a message with the "critical" label.
func (c *MessagesCollector) Critical(message any) { c.push(message, "critical", nil) }

// Error adds a message with the "error" label.
func (c *MessagesCollector) Error(message any) { c.push(message, "error", nil) }

// Warning adds a message with the "warning" label.
func (c *MessagesCollector) Warning(message any) { c.push(message, "warning", nil) }

// Notice adds a message with the "notice" label.
func (c *MessagesCollector) Notice(message any) { c.push(message, "notice", nil) }

// Info adds a message with the "info" label.
func (c *MessagesCollector) Info(message any) { c.push(message, "info", nil) }

// Debug adds a message with the "debug" label.
func (c *MessagesCollector) Debug(message any) { c.push(message, "debug", nil) }

type messageLink struct {
	text, url string
}

// push must be called directly by the exported method, so the caller of
// that method is two frames up.
func (c *MessagesCollector) push(message any, label string, contextData any) {
	formatter := c.Formatter()
	context := toObject(contextData)

	switch m := message.(type) {
	case error:
		message = m.Error()
	case fmt.Stringer:
		message = m.String()
	}
	text, isString := message.(string)
	if isString && len(context) > 0 {
		text = Interpolate(text, context)
	}

	var messageText, messageHTML, messageJSON any
	var plain string
	switch m := message.(type) {
	case string:
		messageText = formatter.FormatVar(text)
		plain = text
	case messageLink:
		messageText = m.text + ": " + m.url
		messageHTML = `<a href="` + htmlEscape(m.url) + `" target="_blank" class="phpdebugbar-widgets-external-link">` + htmlEscape(m.text) + `</a>`
		plain = m.text
	default:
		value := ToValue(m)
		plain = plainText(value)
		formatted := formatter.FormatVar(value)
		_, isObject := formatted.(Object)
		_, isArray := formatted.([]any)
		if formatter.IsJSON() && (isObject || isArray) {
			messageJSON = formatted
		} else {
			// Scalars are shown as text in both modes
			messageText = plain
		}
	}

	var contextOut, contextJSON any
	if len(context) > 0 {
		plainContext := make(Object, len(context))
		jsonContext := make(Object, len(context))
		for i, m := range context {
			formatted := formatter.FormatVar(m.Value)
			jsonContext[i] = Member{Key: m.Key, Value: formatted}
			plainContext[i] = Member{Key: m.Key}
			if !formatter.IsJSON() {
				s, _ := formatted.(string)
				plainContext[i].Value = htmlEscape(s)
			}
		}
		contextOut = plainContext
		if formatter.IsJSON() {
			contextJSON = jsonContext
		}
	}

	now := time.Now()
	c.mu.Lock()
	var link any
	if c.collectFile {
		if _, file, line, ok := runtime.Caller(2 + c.callerSkip); ok {
			link = c.EditorLinks().linkValue(file, line)
		}
	}
	c.messages = append(c.messages, Object{
		{Key: "message", Value: messageText},
		{Key: "message_html", Value: messageHTML},
		{Key: "message_json", Value: messageJSON},
		{Key: "is_string", Value: isString},
		{Key: "context", Value: contextOut},
		{Key: "context_json", Value: contextJSON},
		{Key: "label", Value: label},
		{Key: "time", Value: unixSeconds(now)},
		{Key: "xdebug_link", Value: link},
	})
	c.mu.Unlock()

	c.addTimeMeasure(c.name, "["+label+"]: "+truncateBytes(plain, 100), now, time.Time{}, "")
}

// Aggregate merges messages from another source into this collector.
func (c *MessagesCollector) Aggregate(messages MessagesAggregate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.aggregates = append(c.aggregates, messages)
}

// Messages returns all messages, including aggregated ones, ordered by time.
func (c *MessagesCollector) Messages() []Object {
	c.mu.Lock()
	messages := append([]Object(nil), c.messages...)
	aggregates := append([]MessagesAggregate(nil), c.aggregates...)
	c.mu.Unlock()

	for _, aggregate := range aggregates {
		name := aggregate.Name()
		for _, m := range aggregate.Messages() {
			m = append(Object(nil), m...)
			m.Set("collector", name)
			messages = append(messages, m)
		}
	}
	sort.SliceStable(messages, func(i, j int) bool {
		a, _ := toFloat(messages[i].Get("time"))
		b, _ := toFloat(messages[j].Get("time"))
		return a < b
	})
	return messages
}

// Clear deletes all messages.
func (c *MessagesCollector) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.messages = nil
}

func plainText(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case []any:
		return fmt.Sprintf("array(%d)", len(v))
	case Object:
		return fmt.Sprintf("object(%d)", len(v))
	default:
		return encodeString(v)
	}
}

// Interpolate replaces "{key}" placeholders in a message with values from
// the context.
func Interpolate(message string, context Object) string {
	var b strings.Builder
	rest := message
	for {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			break
		}
		b.WriteString(rest[:open])
		after := rest[open+1:]
		end := strings.IndexByte(after, '}')
		value, ok := any(nil), false
		if end >= 0 {
			value, ok = context.Lookup(after[:end])
		}
		if !ok {
			b.WriteByte('{')
			rest = after
			continue
		}
		switch v := ToValue(value).(type) {
		case nil:
		case string:
			b.WriteString(v)
		case []any, Object:
			b.WriteString("array" + encodeString(v))
		default:
			b.WriteString(encodeString(v))
		}
		rest = after[end+1:]
	}
	b.WriteString(rest)
	return b.String()
}

// Name implements [DataCollector].
func (c *MessagesCollector) Name() string {
	return c.name
}

// Collect implements [DataCollector].
func (c *MessagesCollector) Collect() any {
	messages := c.Messages()
	return Object{
		{Key: "count", Value: len(messages)},
		{Key: "messages", Value: messages},
	}
}

// Widgets implements [Renderable].
func (c *MessagesCollector) Widgets() []Widget {
	return []Widget{
		{Name: c.name, Options: Object{
			{Key: "icon", Value: "logs"},
			{Key: "widget", Value: "PhpDebugBar.Widgets.MessagesWidget"},
			{Key: "map", Value: c.name + ".messages"},
			{Key: "default", Value: "[]"},
		}},
		{Name: c.name + ":badge", Options: Object{
			{Key: "map", Value: c.name + ".count"},
			{Key: "default", Value: "null"},
		}},
	}
}

// Reset implements [Resettable].
func (c *MessagesCollector) Reset() {
	c.Clear()
}
