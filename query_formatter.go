package debugbar

import (
	"strconv"
	"strings"
)

// Source describes where a query was issued from.
type Source struct {
	Namespace string
	Name      string
	File      string
	Line      int
}

// QueryFormatter formats SQL statements and their bindings.
type QueryFormatter struct{}

type sqlChar struct {
	c      rune
	quoted bool
}

// scanSQL walks over SQL, marking the characters inside single quotes.
func scanSQL(sql string) []sqlChar {
	out := make([]sqlChar, 0, len(sql))
	inQuote, escaped := false, false
	for _, c := range sql {
		if inQuote {
			out = append(out, sqlChar{c, true})
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '\'':
				inQuote = false
			}
			continue
		}
		if c == '\'' {
			inQuote = true
		}
		out = append(out, sqlChar{c, c == '\''})
	}
	return out
}

func isPlaceholder(chars []sqlChar, i int) bool {
	return i < len(chars) && chars[i].c == '?' && !chars[i].quoted
}

// FormatSQL removes escaped placeholders and collapses whitespace around
// newlines.
func (QueryFormatter) FormatSQL(sql string) string {
	chars := scanSQL(sql)
	var b strings.Builder
	for i := 0; i < len(chars); i++ {
		if isPlaceholder(chars, i) && isPlaceholder(chars, i+1) {
			i++
		}
		b.WriteRune(chars[i].c)
	}
	lines := strings.Split(b.String(), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// CheckBindings converts bindings to scalars that can be rendered into a
// statement.
func (f QueryFormatter) CheckBindings(bindings []any) []any {
	out := make([]any, len(bindings))
	for i, binding := range bindings {
		switch v := ToValue(binding).(type) {
		case []any:
			inner := f.CheckBindings(v)
			parts := make([]string, len(inner))
			for j, item := range inner {
				if item != nil {
					parts[j] = scalarString(item)
				}
			}
			out[i] = "[" + strings.Join(parts, ",") + "]"
		case Object:
			out[i] = encodeString(v)
		default:
			out[i] = v
		}
	}
	return out
}

// FormatSource formats the origin of a query as "name:line".
func (QueryFormatter) FormatSource(source *Source, short bool) string {
	if source == nil {
		return ""
	}
	var b strings.Builder
	if !short && source.Namespace != "" {
		b.WriteString(source.Namespace)
		b.WriteString("::")
	}
	switch {
	case source.Name != "" && short:
		b.WriteString(basename(source.Name))
	case source.Name != "":
		b.WriteString(source.Name)
	case source.File != "":
		b.WriteString(basename(source.File))
	default:
		return ""
	}
	line := source.Line
	if line <= 0 {
		line = 1
	}
	b.WriteByte(':')
	b.WriteString(strconv.Itoa(line))
	return b.String()
}

func (f QueryFormatter) renderBindings(bindings []any) []string {
	checked := f.CheckBindings(bindings)
	out := make([]string, len(checked))
	for i, binding := range checked {
		switch v := binding.(type) {
		case nil:
			out[i] = "NULL"
		case bool:
			out[i] = strings.ToUpper(strconv.FormatBool(v))
		case string:
			out[i] = f.Quote(v)
		default:
			out[i] = encodeString(v)
		}
	}
	return out
}

// FormatSQLWithBindings replaces positional ("?", "$1") placeholders with
// the given bindings.
func (f QueryFormatter) FormatSQLWithBindings(sql string, bindings []any) string {
	rendered := f.renderBindings(bindings)
	chars := scanSQL(sql)
	var b strings.Builder
	next := 0
	for i := 0; i < len(chars); i++ {
		c := chars[i]
		if c.quoted {
			b.WriteRune(c.c)
			continue
		}
		switch c.c {
		case '?':
			// "??" is an escaped question mark
			if isPlaceholder(chars, i+1) {
				b.WriteString("??")
				i++
				continue
			}
			if next < len(rendered) {
				b.WriteString(rendered[next])
				next++
				continue
			}
		case '$':
			end := i + 1
			for end < len(chars) && chars[end].c >= '0' && chars[end].c <= '9' {
				end++
			}
			digits := make([]rune, 0, end-i-1)
			for _, d := range chars[i+1 : end] {
				digits = append(digits, d.c)
			}
			if n, err := strconv.Atoi(string(digits)); err == nil && n >= 1 && n <= len(rendered) {
				b.WriteString(rendered[n-1])
				i = end - 1
				continue
			}
		}
		b.WriteRune(c.c)
	}
	return b.String()
}

func isIdentChar(c rune) bool {
	return c == '_' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// FormatSQLWithNamedBindings replaces named (":name") placeholders with the
// given bindings.
func (f QueryFormatter) FormatSQLWithNamedBindings(sql string, bindings Object) string {
	values := make([]any, len(bindings))
	names := make([]string, len(bindings))
	for i, m := range bindings {
		values[i] = m.Value
		names[i] = strings.TrimLeft(m.Key, ":@$")
	}
	rendered := f.renderBindings(values)

	chars := scanSQL(sql)
	var b strings.Builder
outer:
	for i := 0; i < len(chars); i++ {
		c := chars[i]
		prevIsColon := i > 0 && chars[i-1].c == ':'
		if !c.quoted && (c.c == ':' || c.c == '@') && !prevIsColon {
			end := i + 1
			for end < len(chars) && isIdentChar(chars[end].c) {
				end++
			}
			ident := make([]rune, 0, end-i-1)
			for _, d := range chars[i+1 : end] {
				ident = append(ident, d.c)
			}
			for pos, name := range names {
				if name == string(ident) {
					b.WriteString(rendered[pos])
					i = end - 1
					continue outer
				}
			}
		}
		b.WriteRune(c.c)
	}
	return b.String()
}

var sqlQuoter = strings.NewReplacer(
	`\`, `\\`,
	"\x00", `\0`,
	"\n", `\n`,
	"\r", `\r`,
	"'", `\'`,
	`"`, `\"`,
	"\x1a", `\Z`,
)

// Quote quotes a string for display inside a statement.
func (QueryFormatter) Quote(value string) string {
	return "'" + sqlQuoter.Replace(value) + "'"
}
