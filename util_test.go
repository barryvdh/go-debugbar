package debugbar

import (
	"testing"
	"time"
)

func TestFormatDatetime(t *testing.T) {
	for unix, want := range map[int64]string{
		0:             "1970-01-01 00:00:00",
		1_700_000_000: "2023-11-14 22:13:20",
		951_782_400:   "2000-02-29 00:00:00",
	} {
		if got := formatDatetime(time.Unix(unix, 500_000_000)); got != want {
			t.Errorf("%d: got %s, want %s", unix, got, want)
		}
	}
}

func TestURLEncoding(t *testing.T) {
	if got := rawURLEncode("a b/ü~"); got != "a%20b%2F%C3%BC~" {
		t.Error(got)
	}
	for in, want := range map[string]string{
		"a%20b%2F%C3%BC+c": "a b/ü c",
		"100%":             "100%",
		"%zz%4":            "%zz%4",
	} {
		if got := urlDecode(in); got != want {
			t.Errorf("%s: got %s, want %s", in, got, want)
		}
	}
	if got := encodeString(parseQuery("op=get&id=a%2Fb&flag")); got != `{"op":"get","id":"a/b","flag":""}` {
		t.Error(got)
	}
}

func TestHTMLEscape(t *testing.T) {
	if got := htmlEscape(`<a href="x">it's & more</a>`); got != "&lt;a href=&quot;x&quot;&gt;it&#039;s &amp; more&lt;/a&gt;" {
		t.Error(got)
	}
}

func TestFnmatch(t *testing.T) {
	for _, c := range []struct {
		pattern, text string
		want          bool
	}{
		{"/foo*", "/foo/bar", true},
		{"*bar", "/foo/bar", true},
		{"a?c", "abc", true},
		{"a?c", "ac", false},
		{"x[0-9]y", "x5y", true},
		{"x[!0-9]y", "x5y", false},
		{"*", "", true},
		{"abc", "abcd", false},
		{"a*b*c", "a--b--b--c", true},
		{`a\*c`, "a*c", true},
		{`a\*c`, "abc", false},
		{"a[b", "a[b", true},
	} {
		if got := fnmatch(c.pattern, c.text); got != c.want {
			t.Errorf("fnmatch(%q, %q) = %v", c.pattern, c.text, got)
		}
	}
}

func TestRoundStr(t *testing.T) {
	for _, c := range []struct {
		value     float64
		precision int
		want      string
	}{
		{1.5, 2, "1.5"},
		{2.0, 2, "2"},
		{1.23456, 2, "1.23"},
		{300.0, 0, "300"},
	} {
		if got := roundStr(c.value, c.precision); got != c.want {
			t.Errorf("roundStr(%v, %d) = %s", c.value, c.precision, got)
		}
	}
}

func TestStringHelpers(t *testing.T) {
	if got := truncateBytes("aüb", 2); got != "a" {
		t.Error(got)
	}
	if got := basename(`C:\x\y.go`); got != "y.go" {
		t.Error(got)
	}
	if got := basename("/a/b/"); got != "b" {
		t.Error(got)
	}
	if got := ucfirst("élan vital"); got != "Élan vital" {
		t.Error(got)
	}
	if got := hashHex(nil); got != "cbf29ce484222325" {
		t.Error(got)
	}
	if got := asciiLower("</BODY>İ"); got != "</body>İ" {
		t.Error(got)
	}
}
