package debugbar

import (
	"testing"
)

// mustDecode parses a JSON literal.
func mustDecode(t *testing.T, literal string) any {
	t.Helper()
	v, err := Decode([]byte(literal))
	if err != nil {
		t.Fatalf("invalid JSON %q: %v", literal, err)
	}
	return v
}

// sameValue compares two values of the JSON data model. Numbers are
// compared by value and the order of object keys is ignored.
func sameValue(a, b any) bool {
	a, b = ToValue(a), ToValue(b)
	if x, ok := toFloat(a); ok {
		y, ok := toFloat(b)
		return ok && x == y
	}
	switch x := a.(type) {
	case Object:
		y, ok := b.(Object)
		if !ok || len(x) != len(y) {
			return false
		}
		for _, m := range x {
			other, ok := y.Lookup(m.Key)
			if !ok || !sameValue(m.Value, other) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !sameValue(x[i], y[i]) {
				return false
			}
		}
		return true
	default:
		return a == b
	}
}

// eq fails the test when got and want are different JSON values.
func eq(t *testing.T, got, want any) {
	t.Helper()
	if !sameValue(got, want) {
		t.Fatalf("got  %s\nwant %s", encodeString(ToValue(got)), encodeString(ToValue(want)))
	}
}

// eqJSON fails the test when got differs from the JSON literal.
func eqJSON(t *testing.T, got any, literal string) {
	t.Helper()
	eq(t, got, mustDecode(t, literal))
}

func str(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("expected a string, got %T (%v)", v, v)
	}
	return s
}

func num(t *testing.T, v any) float64 {
	t.Helper()
	n, ok := toFloat(v)
	if !ok {
		t.Fatalf("expected a number, got %T (%v)", v, v)
	}
	return n
}

func array(t *testing.T, v any) []any {
	t.Helper()
	a, ok := ToValue(v).([]any)
	if !ok {
		t.Fatalf("expected an array, got %T (%v)", v, v)
	}
	return a
}

// collect returns the normalized data of a collector.
func collect(c DataCollector) any {
	return ToValue(c.Collect())
}

type mockCollector struct {
	name string
	data any
}

func (m mockCollector) Name() string { return m.name }
func (m mockCollector) Collect() any { return m.data }
