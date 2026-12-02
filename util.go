package debugbar

import (
	"fmt"
	"hash/fnv"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// unixSeconds returns t as unix time in seconds with sub-second precision.
func unixSeconds(t time.Time) float64 {
	return float64(t.UnixMicro()) / 1e6
}

// formatDatetime formats a time as "YYYY-MM-DD HH:MM:SS" in UTC.
func formatDatetime(t time.Time) string {
	return t.UTC().Format("2006-01-02 15:04:05")
}

const upperHex = "0123456789ABCDEF"

// rawURLEncode percent-encodes everything except RFC 3986 unreserved characters.
func rawURLEncode(s string) string {
	var b strings.Builder
	b.Grow(len(s) * 3 / 2)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9',
			c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(upperHex[c>>4])
			b.WriteByte(upperHex[c&15])
		}
	}
	return b.String()
}

func unhex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

// urlDecode decodes a percent-encoded string ('+' becomes a space). Invalid
// escapes are kept as they are.
func urlDecode(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '+':
			out = append(out, ' ')
		case c == '%' && i+2 < len(s):
			h, ok1 := unhex(s[i+1])
			l, ok2 := unhex(s[i+2])
			if ok1 && ok2 {
				out = append(out, h<<4|l)
				i += 2
			} else {
				out = append(out, '%')
			}
		default:
			out = append(out, c)
		}
	}
	return strings.ToValidUTF8(string(out), string(utf8.RuneError))
}

// parseQuery parses a query string into decoded pairs, keeping their order.
func parseQuery(query string) Object {
	out := Object{}
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		k, v, _ := strings.Cut(pair, "=")
		out.Set(urlDecode(k), urlDecode(v))
	}
	return out
}

var htmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
	`"`, "&quot;",
	"'", "&#039;",
)

// htmlEscape escapes a string for use in HTML text and attributes.
func htmlEscape(s string) string {
	return htmlEscaper.Replace(s)
}

// fnmatch is shell-style wildcard matching supporting '*', '?' and '[...]'
// classes. Unlike [path.Match], '*' also matches path separators.
func fnmatch(pattern, text string) bool {
	p, t := []rune(pattern), []rune(text)
	pi, ti := 0, 0
	starP, starT := -1, 0
	for ti < len(t) {
		matched := false
		if pi < len(p) {
			switch c := p[pi]; {
			case c == '*':
				starP, starT = pi, ti
				pi++
				continue
			case c == '?':
				matched = true
				pi++
			case c == '[':
				if ok, next, closed := matchClass(p, pi, t[ti]); closed {
					if ok {
						matched = true
						pi = next
					}
				} else if t[ti] == '[' {
					matched = true
					pi++
				}
			case c == '\\' && pi+1 < len(p):
				if p[pi+1] == t[ti] {
					matched = true
					pi += 2
				}
			default:
				if c == t[ti] {
					matched = true
					pi++
				}
			}
		}
		switch {
		case matched:
			ti++
		case starP >= 0:
			pi = starP + 1
			starT++
			ti = starT
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// matchClass matches a '[...]' class starting at p[start]. closed is false
// when the class is not terminated.
func matchClass(p []rune, start int, c rune) (matched bool, next int, closed bool) {
	i := start + 1
	negate := i < len(p) && (p[i] == '!' || p[i] == '^')
	if negate {
		i++
	}
	first := true
	for i < len(p) {
		if p[i] == ']' && !first {
			return matched != negate, i + 1, true
		}
		first = false
		if i+2 < len(p) && p[i+1] == '-' && p[i+2] != ']' {
			if p[i] <= c && c <= p[i+2] {
				matched = true
			}
			i += 3
		} else {
			if p[i] == c {
				matched = true
			}
			i++
		}
	}
	return false, 0, false
}

// truncateBytes truncates s to at most max bytes without splitting a character.
func truncateBytes(s string, max int) string {
	if len(s) <= max {
		return s
	}
	end := max
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

// basename returns the last path component, for both kinds of separators.
func basename(path string) string {
	path = strings.TrimRight(path, `/\`)
	if i := strings.LastIndexAny(path, `/\`); i >= 0 {
		return path[i+1:]
	}
	return path
}

// hashHex is a stable 64-bit FNV-1a hash rendered as hex, used for cache
// busting and ETags.
func hashHex(data []byte) string {
	h := fnv.New64a()
	h.Write(data)
	return fmt.Sprintf("%016x", h.Sum64())
}

// roundTo rounds to the given number of decimals.
func roundTo(value float64, precision int) float64 {
	factor := math.Pow10(precision)
	return math.Round(value*factor) / factor
}

// roundStr rounds to the given number of decimals and renders the result
// without trailing zeros.
func roundStr(value float64, precision int) string {
	s := strconv.FormatFloat(roundTo(value, precision), 'f', precision, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func ucfirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return ""
	}
	return strings.ToUpper(string(r)) + s[size:]
}

// nullable returns nil for an empty string, so it is encoded as null.
func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// asciiLower lowercases ASCII letters only, so byte offsets stay the same.
func asciiLower(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, s)
}
