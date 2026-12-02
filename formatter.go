package debugbar

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// VarDumper selects how variables are prepared for the frontend.
type VarDumper int

const (
	// VarDumperJSON sends values as JSON; the browser renders them as
	// interactive trees.
	VarDumperJSON VarDumper = iota
	// VarDumperText renders values to plain text on the server.
	VarDumperText
)

// DataFormatter formats values collected by the data collectors.
type DataFormatter struct {
	VarDumper VarDumper
	// MaxString is the length in bytes after which strings are truncated.
	MaxString int
	// MaxItems is the number of items after which arrays and objects are cut.
	MaxItems int
	// MaxDepth is the nesting depth after which values are cut.
	MaxDepth int
}

// NewDataFormatter returns a formatter with the default limits.
func NewDataFormatter(dumper VarDumper) DataFormatter {
	return DataFormatter{VarDumper: dumper, MaxString: 10_000, MaxItems: 1000, MaxDepth: 5}
}

// IsJSON reports whether values are sent as JSON.
func (f DataFormatter) IsJSON() bool {
	return f.VarDumper == VarDumperJSON
}

// FormatVar formats a variable for display. The value is converted with
// [ToValue] first.
func (f DataFormatter) FormatVar(data any) any {
	return f.format(ToValue(data), f.MaxDepth)
}

// FormatVarShallow formats a variable, keeping only its first level.
func (f DataFormatter) FormatVarShallow(data any) any {
	return f.format(ToValue(data), 1)
}

func (f DataFormatter) format(data any, maxDepth int) any {
	if f.IsJSON() {
		return f.limit(data, 0, maxDepth)
	}
	switch v := data.(type) {
	case string:
		return f.limitString(v, "[truncated ", " chars]")
	case Object, []any:
		var out bytes.Buffer
		if err := json.Indent(&out, []byte(encodeString(f.limit(v, 0, maxDepth))), "", "  "); err != nil {
			return ""
		}
		return out.String()
	default:
		return encodeString(v)
	}
}

func (f DataFormatter) limitString(s, prefix, suffix string) string {
	if len(s) <= f.MaxString {
		return s
	}
	head := truncateBytes(s, f.MaxString)
	return head + prefix + strconv.Itoa(len(s)-len(head)) + suffix
}

func (f DataFormatter) limit(data any, depth, maxDepth int) any {
	switch v := data.(type) {
	case string:
		return f.limitString(v, "[..", "]")
	case []any:
		if depth > maxDepth {
			return cutMarker(len(v))
		}
		if len(v) <= f.MaxItems {
			out := make([]any, len(v))
			for i, item := range v {
				out[i] = f.limit(item, depth+1, maxDepth)
			}
			return out
		}
		// A list cannot carry the cut marker, so it becomes a keyed object
		out := make(Object, 0, f.MaxItems+1)
		for i, item := range v[:f.MaxItems] {
			out = append(out, Member{Key: strconv.Itoa(i), Value: f.limit(item, depth+1, maxDepth)})
		}
		return append(out, Member{Key: "_cut", Value: int64(len(v) - f.MaxItems)})
	case Object:
		if depth > maxDepth {
			return cutMarker(len(v))
		}
		out := make(Object, 0, min(len(v), f.MaxItems+1))
		for i, m := range v {
			if i >= f.MaxItems {
				break
			}
			out.Set(EscapeKey(m.Key), f.limit(m.Value, depth+1, maxDepth))
		}
		if len(v) > f.MaxItems {
			out.Set("_cut", int64(len(v)-f.MaxItems))
		}
		return out
	default:
		return data
	}
}

// FormatDuration formats a duration given in seconds.
func (f DataFormatter) FormatDuration(seconds float64) string {
	return FormatDuration(seconds)
}

// FormatBytes formats a size given in bytes.
func (f DataFormatter) FormatBytes(size int64, precision int) string {
	return FormatBytes(size, precision)
}

func cutMarker(count int) Object {
	if count == 0 {
		return Object{}
	}
	return Object{{Key: "_cut", Value: int64(count)}}
}

func isMetaKey(key string) bool {
	switch strings.TrimLeft(key, `\`) {
	case "_vd", "_cut", "_sd", "_link":
		return true
	}
	return false
}

// EscapeKey escapes keys that collide with the metadata keys used by the
// frontend renderer.
func EscapeKey(key string) string {
	if isMetaKey(key) {
		return `\` + key
	}
	return key
}

// UnescapeKey reverses [EscapeKey].
func UnescapeKey(key string) string {
	if rest, ok := strings.CutPrefix(key, `\`); ok && isMetaKey(key) {
		return rest
	}
	return key
}

// FormatDuration formats a duration given in seconds, e.g. "12.5ms".
func FormatDuration(seconds float64) string {
	switch {
	case seconds < 0.001:
		return roundStr(seconds*1_000_000, 0) + "μs"
	case seconds < 0.1:
		return roundStr(seconds*1000, 2) + "ms"
	case seconds < 1:
		return roundStr(seconds*1000, 0) + "ms"
	default:
		return roundStr(seconds, 2) + "s"
	}
}

// FormatBytes formats a size given in bytes, e.g. "1.5KB".
func FormatBytes(size int64, precision int) string {
	if size == 0 {
		return "0B"
	}
	sign := ""
	value := float64(size)
	if size < 0 {
		sign = "-"
		value = -value
	}
	suffixes := []string{"B", "KB", "MB", "GB", "TB"}
	idx := 0
	for value >= 1024 && idx < len(suffixes)-1 {
		value /= 1024
		idx++
	}
	return sign + roundStr(value, precision) + suffixes[idx]
}
