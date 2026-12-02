package debugbar

import "testing"

func TestFormatDuration(t *testing.T) {
	for seconds, want := range map[float64]string{
		0.0001: "100μs",
		0.0125: "12.5ms",
		0.3:    "300ms",
		1.0:    "1s",
		1.5:    "1.5s",
		1.239:  "1.24s",
	} {
		if got := FormatDuration(seconds); got != want {
			t.Errorf("%v: got %s, want %s", seconds, got, want)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	for _, c := range []struct {
		size      int64
		precision int
		want      string
	}{
		{0, 2, "0B"},
		{1024, 2, "1KB"},
		{1536, 2, "1.5KB"},
		{-1536, 2, "-1.5KB"},
		{2 * 1024 * 1024, 0, "2MB"},
		{999, 2, "999B"},
	} {
		if got := FormatBytes(c.size, c.precision); got != c.want {
			t.Errorf("FormatBytes(%d, %d) = %s", c.size, c.precision, got)
		}
	}
}

func TestJSONScalarsPassThrough(t *testing.T) {
	f := NewDataFormatter(VarDumperJSON)
	eq(t, f.FormatVar("foo"), "foo")
	eq(t, f.FormatVar(1.5), 1.5)
	eq(t, f.FormatVar(nil), nil)
	eqJSON(t, f.FormatVar(mustDecode(t, `{"a": [1, true]}`)), `{"a": [1, true]}`)
}

func TestJSONLimits(t *testing.T) {
	f := DataFormatter{MaxString: 3, MaxItems: 2, MaxDepth: 1}
	eq(t, f.FormatVar("abcdef"), "abc[..3]")
	eqJSON(t, f.FormatVar([]int{1, 2, 3, 4}), `{"0": 1, "1": 2, "_cut": 2}`)
	eqJSON(t, f.FormatVar(mustDecode(t, `{"a": 1, "b": 2, "c": 3}`)), `{"a": 1, "b": 2, "_cut": 1}`)
	eqJSON(t, f.FormatVar(mustDecode(t, `{"a": {"b": {"c": 1}}}`)), `{"a": {"b": {"_cut": 1}}}`)
	eqJSON(t, f.FormatVar(mustDecode(t, `{"a": {"b": {}}}`)), `{"a": {"b": {}}}`)
	eqJSON(t, f.FormatVarShallow(mustDecode(t, `{"a": {"b": {"c": 1}}}`)), `{"a": {"b": {"_cut": 1}}}`)
}

func TestMultibyteTruncationKeepsCharBoundaries(t *testing.T) {
	f := NewDataFormatter(VarDumperJSON)
	f.MaxString = 2
	eq(t, f.FormatVar("aüb"), "a[..3]")
}

func TestMetaKeysAreEscaped(t *testing.T) {
	f := NewDataFormatter(VarDumperJSON)
	eqJSON(t, f.FormatVar(mustDecode(t, `{"_cut": 1, "\\_vd": 2, "x": 3}`)), `{"\\_cut": 1, "\\\\_vd": 2, "x": 3}`)
	for in, want := range map[string]string{`\_cut`: "_cut", "_cut": "_cut", `\other`: `\other`} {
		if got := UnescapeKey(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
}

func TestTextDumper(t *testing.T) {
	f := NewDataFormatter(VarDumperText)
	if f.IsJSON() {
		t.Fatal("text dumper is not JSON")
	}
	eq(t, f.FormatVar("foo"), "foo")
	eq(t, f.FormatVar(true), "true")
	eq(t, f.FormatVar(nil), "null")
	eq(t, f.FormatVar(42), "42")
	eq(t, f.FormatVar([]int{1}), "[\n  1\n]")
	eq(t, f.FormatVar(map[string]any{}), "{}")
	f.MaxString = 3
	eq(t, f.FormatVar("abcdef"), "abc[truncated 3 chars]")
}
