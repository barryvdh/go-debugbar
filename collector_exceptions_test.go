package debugbar

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

type outerError struct{ inner error }

func (e *outerError) Error() string { return "outer failed" }
func (e *outerError) Unwrap() error { return e.inner }

func outer() error {
	return &outerError{errors.New("inner failed")}
}

func TestAddsErrorsWithLocationAndSourceLines(t *testing.T) {
	c := NewExceptionsCollector("", "")
	_, _, line, _ := runtime.Caller(0)
	c.AddError(outer())
	data := collect(c)
	eq(t, Dig(data, "count"), 1)
	e := Dig(data, "exceptions", 0)
	eq(t, Dig(e, "message"), "outer failed")
	eq(t, Dig(e, "type"), "*debugbar.outerError")
	eq(t, Dig(e, "line"), line+1)
	if file := str(t, Dig(e, "file")); !strings.HasSuffix(file, "collector_exceptions_test.go") {
		t.Fatal(file)
	}
	lines := array(t, Dig(e, "surrounding_lines"))
	if len(lines) != 7 {
		t.Fatal(len(lines))
	}
	if !strings.Contains(str(t, lines[3]), "c.AddError(outer())") {
		t.Fatal(lines[3])
	}
	eq(t, Dig(e, "stack_trace"), nil)
	eq(t, Dig(e, "xdebug_link"), nil)

	c.AddError(nil)
	eq(t, Dig(collect(c), "count"), 1)
}

func TestChainsWrappedErrors(t *testing.T) {
	c := NewExceptionsCollector("", "")
	c.SetChainErrors(true)
	c.AddError(fmt.Errorf("wrapped: %w", outer()))
	var messages []string
	for _, e := range c.Exceptions() {
		messages = append(messages, str(t, e.Get("message")))
	}
	if got := strings.Join(messages, "|"); got != "wrapped: outer failed|outer failed|inner failed" {
		t.Fatal(got)
	}
}

func TestMissingFile(t *testing.T) {
	c := NewExceptionsCollector("", "")
	c.AddErrorAt(outer(), "/nope/missing.go", 3)
	e := c.Exceptions()[0]
	eqJSON(t, e.Get("surrounding_lines"), `["Cannot open the file (nope/missing.go) in which the exception occurred"]`)
	eq(t, e.Get("file"), "nope/missing.go")
}

func TestCapturesBacktraces(t *testing.T) {
	c := NewExceptionsCollector("", "")
	c.CaptureBacktrace(true)
	c.AddError(outer())
	e := c.Exceptions()[0]
	if trace := str(t, e.Get("stack_trace")); !strings.Contains(trace, "TestCapturesBacktraces") {
		t.Fatal(trace)
	}
	if frames := array(t, e.Get("stack_trace_json")); len(frames) < 3 {
		t.Fatal(frames)
	}
}

func panics() {
	var m map[string]int
	m["boom"] = 1
}

func TestAddsPanics(t *testing.T) {
	c := NewExceptionsCollector("", "")
	func() {
		defer func() {
			if r := recover(); r != nil {
				c.AddPanic(r)
			}
		}()
		panics()
	}()
	e := c.Exceptions()[0]
	eq(t, e.Get("type"), "panic")
	eq(t, e.Get("message"), "assignment to entry in nil map")
	if !strings.Contains(strings.Join(toStrings(t, e.Get("surrounding_lines")), ""), `m["boom"] = 1`) {
		t.Fatal(e.Get("surrounding_lines"))
	}
	if !strings.Contains(str(t, e.Get("stack_trace")), "panics") {
		t.Fatal(e.Get("stack_trace"))
	}

	// Without a panic the caller is recorded
	c.AddPanic("manual")
	e = c.Exceptions()[1]
	eq(t, e.Get("message"), "manual")
	if !strings.HasSuffix(str(t, e.Get("file")), "collector_exceptions_test.go") {
		t.Fatal(e.Get("file"))
	}
}

func toStrings(t *testing.T, v any) []string {
	t.Helper()
	var out []string
	for _, item := range array(t, v) {
		out = append(out, str(t, item))
	}
	return out
}

func TestCountsRepeatedWarnings(t *testing.T) {
	c := NewExceptionsCollector("", "")
	c.AddWarning("deprecated", "old api", "internal/a.go", 1)
	c.AddWarning("deprecated", "old api", "internal/a.go", 1)
	c.AddWarning("deprecated", "old api", "internal/a.go", 2)
	all := c.Exceptions()
	if len(all) != 2 {
		t.Fatal(len(all))
	}
	eq(t, all[0].Get("count"), 2)
	eq(t, all[1].Get("count"), 1)
	c.Reset()
	eq(t, Dig(collect(c), "count"), 0)
	c.AddWarning("deprecated", "old api", "internal/a.go", 1)
	eq(t, c.Exceptions()[0].Get("count"), 1)
}
