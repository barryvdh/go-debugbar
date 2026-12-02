package debugbar_test

import (
	"testing"

	debugbar "github.com/barryvdh/go-debugbar"
)

// encode renders a value as canonical JSON, for comparisons.
func encode(t *testing.T, v any) string {
	t.Helper()
	data, err := debugbar.Encode(debugbar.ToValue(v))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// eq fails the test when got and want encode to different JSON.
func eq(t *testing.T, got, want any) {
	t.Helper()
	if g, w := encode(t, got), encode(t, want); g != w {
		t.Fatalf("got  %s\nwant %s", g, w)
	}
}

func decode(t *testing.T, literal string) any {
	t.Helper()
	v, err := debugbar.Decode([]byte(literal))
	if err != nil {
		t.Fatalf("invalid JSON %q: %v", literal, err)
	}
	return v
}

func str(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("expected a string, got %T (%v)", v, v)
	}
	return s
}

func ids(t *testing.T, results []debugbar.Object) []string {
	t.Helper()
	out := []string{}
	for _, meta := range results {
		out = append(out, str(t, meta.Get("id")))
	}
	return out
}

type mockCollector struct {
	name string
	data any
}

func (m mockCollector) Name() string { return m.name }
func (m mockCollector) Collect() any { return m.data }

func mock() mockCollector {
	return mockCollector{"mock", []string{"foo"}}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func errorIs(t *testing.T, err error, message string) {
	t.Helper()
	if err == nil || err.Error() != message {
		t.Fatalf("got error %v, want %q", err, message)
	}
}
