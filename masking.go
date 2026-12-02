package debugbar

import (
	"slices"
	"strings"
)

// SensitiveKeys are always treated as sensitive when they appear anywhere in
// a key name.
var SensitiveKeys = []string{"password", "secret", "token", "authorization"}

// MaskedKeys hides the values of sensitive keys.
type MaskedKeys struct {
	keys []string
}

// Add adds keys to mask. Keys are case-insensitive and may contain glob
// wildcards.
func (m *MaskedKeys) Add(keys ...string) {
	for _, key := range keys {
		key = strings.ToLower(key)
		if !slices.Contains(m.keys, key) {
			m.keys = append(m.keys, key)
		}
	}
}

// IsMasked reports whether the value of key must be hidden.
func (m MaskedKeys) IsMasked(key string) bool {
	key = strings.ToLower(key)
	if key == "phpdebugbar_stack_data" {
		return true
	}
	for _, k := range m.keys {
		if k == key || (strings.ContainsAny(k, "*?[]") && fnmatch(k, key)) {
			return true
		}
	}
	for _, needle := range SensitiveKeys {
		if strings.Contains(key, needle) {
			return true
		}
	}
	return false
}

// MaskValue masks a single value, keeping a hint of longer strings.
func MaskValue(value any) string {
	s, ok := value.(string)
	if !ok {
		return "***"
	}
	chars := []rune(s)
	switch n := len(chars); {
	case n > 9:
		return string(chars[:2]) + "***" + string(chars[n-2:])
	case n > 5:
		return string(chars[:2]) + "***"
	default:
		return strings.Repeat("*", n)
	}
}

// Hide returns a copy of data in which the values of sensitive keys are
// masked, at any depth. Nested keys can be addressed with dot notation
// ("parent.child").
func (m MaskedKeys) Hide(data any) any {
	return m.hide(ToValue(data), "")
}

func (m MaskedKeys) hide(data any, prefix string) any {
	switch v := data.(type) {
	case Object:
		out := make(Object, len(v))
		for i, member := range v {
			prefixed := member.Key
			masked := m.IsMasked(member.Key)
			if prefix != "" {
				prefixed = prefix + "." + member.Key
				masked = masked || m.IsMasked(prefixed)
			}
			if masked {
				out[i] = Member{Key: member.Key, Value: MaskValue(member.Value)}
			} else {
				out[i] = Member{Key: member.Key, Value: m.hide(member.Value, prefixed)}
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = m.hide(item, prefix)
		}
		return out
	default:
		return data
	}
}

func (m MaskedKeys) clone() MaskedKeys {
	return MaskedKeys{keys: slices.Clone(m.keys)}
}
