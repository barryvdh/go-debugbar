package debugbar

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
)

// ExceptionsCollector collects info about errors.
type ExceptionsCollector struct {
	CollectorBase
	name string
	icon string

	mu         sync.Mutex
	exceptions []Object
	// warnings maps a warning signature to its index in exceptions.
	warnings  map[string]int
	chain     bool
	backtrace bool
}

// NewExceptionsCollector creates an exceptions collector. An empty name
// selects the default, "exceptions", and an empty icon "bug".
func NewExceptionsCollector(name, icon string) *ExceptionsCollector {
	if name == "" {
		name = "exceptions"
	}
	if icon == "" {
		icon = "bug"
	}
	return &ExceptionsCollector{name: name, icon: icon, warnings: map[string]int{}}
}

// SetChainErrors also adds the errors wrapped by an added error, as found
// with [errors.Unwrap].
func (c *ExceptionsCollector) SetChainErrors(chain bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.chain = chain
}

// CaptureBacktrace captures a stack trace when an error is added. The trace
// shows where the error was reported, which is not necessarily where it was
// created.
func (c *ExceptionsCollector) CaptureBacktrace(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.backtrace = enabled
}

// AddError adds an error. The location of the caller is recorded as its
// origin.
func (c *ExceptionsCollector) AddError(err error) {
	_, file, line, _ := runtime.Caller(1)
	c.AddErrorAt(err, file, line)
}

// AddErrorAt adds an error that originated at the given file and line.
func (c *ExceptionsCollector) AddErrorAt(err error, file string, line int) {
	if err == nil {
		return
	}
	c.mu.Lock()
	chain, capture := c.chain, c.backtrace
	c.mu.Unlock()

	trace := ""
	if capture {
		trace = string(debug.Stack())
	}
	c.push(fmt.Sprintf("%T", err), err.Error(), file, line, trace)
	if chain {
		for inner := errors.Unwrap(err); inner != nil; inner = errors.Unwrap(inner) {
			c.push(fmt.Sprintf("%T", inner), inner.Error(), file, line, "")
		}
	}
}

// AddPanic adds the value recovered from a panic, with a stack trace. Call
// it from the deferred function that recovers:
//
//	defer func() {
//		if r := recover(); r != nil {
//			exceptions.AddPanic(r)
//		}
//	}()
func (c *ExceptionsCollector) AddPanic(recovered any) {
	file, line := panicLocation()
	message := fmt.Sprint(recovered)
	if err, ok := recovered.(error); ok {
		message = err.Error()
	}
	c.push("panic", message, file, line, string(debug.Stack()))
}

// panicLocation finds the frame that panicked: the first one outside the
// runtime below runtime.gopanic. Without a panic on the stack it returns the
// caller of AddPanic.
func panicLocation() (file string, line int) {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(3, pcs)])
	var first runtime.Frame
	hasFirst, inPanic := false, false
	for {
		frame, more := frames.Next()
		if !hasFirst {
			first, hasFirst = frame, true
		}
		switch {
		case frame.Function == "runtime.gopanic":
			inPanic = true
		case inPanic && !strings.HasPrefix(frame.Function, "runtime."):
			return frame.File, frame.Line
		}
		if !more {
			return first.File, first.Line
		}
	}
}

func (c *ExceptionsCollector) push(typeName, message, file string, line int, trace string) {
	formatter := c.Formatter()
	links := c.EditorLinks()

	var lines []any
	if content, err := os.ReadFile(file); err == nil && file != "" {
		all := strings.SplitAfter(string(content), "\n")
		if n := len(all); n > 0 && all[n-1] == "" {
			all = all[:n-1]
		}
		start := min(max(line-4, 0), len(all))
		for _, l := range all[start:min(start+7, len(all))] {
			lines = append(lines, l)
		}
	} else {
		lines = []any{"Cannot open the file (" + links.NormalizeFilePath(file) + ") in which the exception occurred"}
	}

	var stackTrace, stackTraceJSON any
	if strings.TrimSpace(trace) != "" {
		if formatter.IsJSON() {
			var frames []any
			for _, l := range strings.Split(strings.TrimRight(trace, "\n"), "\n") {
				frames = append(frames, strings.TrimSpace(l))
			}
			stackTraceJSON = formatter.FormatVar(frames)
		}
		stackTrace = strings.TrimRight(trace, " \t\r\n")
	}

	exception := Object{
		{Key: "type", Value: typeName},
		{Key: "message", Value: message},
		{Key: "code", Value: 0},
		{Key: "file", Value: links.NormalizeFilePath(file)},
		{Key: "line", Value: line},
		{Key: "stack_trace", Value: stackTrace},
		{Key: "stack_trace_html", Value: nil},
		{Key: "stack_trace_json", Value: stackTraceJSON},
		{Key: "surrounding_lines", Value: lines},
		{Key: "xdebug_link", Value: links.linkValue(file, line)},
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.exceptions = append(c.exceptions, exception)
}

// AddWarning adds a warning. Identical warnings are counted instead of
// repeated.
func (c *ExceptionsCollector) AddWarning(level, message, file string, line int) {
	links := c.EditorLinks()
	signature := level + "-" + message + "-" + file + "-" + strconv.Itoa(line)
	c.mu.Lock()
	defer c.mu.Unlock()
	if index, ok := c.warnings[signature]; ok {
		warning := append(Object(nil), c.exceptions[index]...)
		count, _ := toInt(warning.Get("count"))
		warning.Set("count", count+1)
		c.exceptions[index] = warning
		return
	}
	c.warnings[signature] = len(c.exceptions)
	c.exceptions = append(c.exceptions, Object{
		{Key: "count", Value: 1},
		{Key: "type", Value: level},
		{Key: "message", Value: message},
		{Key: "code", Value: 0},
		{Key: "file", Value: links.NormalizeFilePath(file)},
		{Key: "line", Value: line},
		{Key: "xdebug_link", Value: links.linkValue(file, line)},
	})
}

// Exceptions returns the collected errors.
func (c *ExceptionsCollector) Exceptions() []Object {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Object(nil), c.exceptions...)
}

// Name implements [DataCollector].
func (c *ExceptionsCollector) Name() string {
	return c.name
}

// Collect implements [DataCollector].
func (c *ExceptionsCollector) Collect() any {
	exceptions := c.Exceptions()
	return Object{
		{Key: "count", Value: len(exceptions)},
		{Key: "exceptions", Value: exceptions},
	}
}

// Widgets implements [Renderable].
func (c *ExceptionsCollector) Widgets() []Widget {
	return []Widget{
		{Name: c.name, Options: Object{
			{Key: "icon", Value: c.icon},
			{Key: "widget", Value: "PhpDebugBar.Widgets.ExceptionsWidget"},
			{Key: "map", Value: c.name + ".exceptions"},
			{Key: "default", Value: "[]"},
		}},
		{Name: c.name + ":badge", Options: Object{
			{Key: "map", Value: c.name + ".count"},
			{Key: "default", Value: "null"},
		}},
	}
}

// Reset implements [Resettable].
func (c *ExceptionsCollector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.exceptions = nil
	c.warnings = map[string]int{}
}
