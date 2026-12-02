package debugbar

import (
	"path/filepath"
	"strconv"
	"strings"
)

// PathMapping maps a path on the server to a path on the developer's
// machine, for editor links.
type PathMapping struct {
	Remote string
	Local  string
}

// EditorLinks builds links that open source files in an editor.
type EditorLinks struct {
	template     string
	ajax         bool
	replacements []PathMapping
}

// EditorTemplates holds the link templates of well-known editors. %f is
// replaced by the file and %l by the line.
var EditorTemplates = map[string]string{
	"sublime":                "subl://open?url=file://%f&line=%l",
	"textmate":               "txmt://open?url=file://%f&line=%l",
	"emacs":                  "emacs://open?url=file://%f&line=%l",
	"macvim":                 "mvim://open/?url=file://%f&line=%l",
	"codelite":               "codelite://open?file=%f&line=%l",
	"phpstorm":               "phpstorm://open?file=%f&line=%l",
	"goland":                 "goland://open?file=%f&line=%l",
	"rustrover":              "rustrover://open?file=%f&line=%l",
	"idea":                   "idea://open?file=%f&line=%l",
	"idea-remote":            "javascript:(()=>{let r=new XMLHttpRequest;r.open('get','http://localhost:63342/api/file/?file=%f&line=%l');r.send();})()",
	"vscode":                 "vscode://file/%f:%l",
	"vscode-insiders":        "vscode-insiders://file/%f:%l",
	"vscode-remote":          "vscode://vscode-remote/%f:%l",
	"vscode-insiders-remote": "vscode-insiders://vscode-remote/%f:%l",
	"vscodium":               "vscodium://file/%f:%l",
	"nova":                   "nova://open?path=%f&line=%l",
	"xdebug":                 "xdebug://%f@%l",
	"atom":                   "atom://core/open/file?filename=%f&line=%l",
	"espresso":               "x-espresso://open?filepath=%f&lines=%l",
	"netbeans":               "netbeans://open/?f=%f:%l",
	"cursor":                 "cursor://file/%f:%l",
	"cursor-remote":          "cursor://vscode-remote/%f:%l",
	"windsurf":               "windsurf://file/%f:%l",
	"zed":                    "zed://file/%f:%l",
	"antigravity":            "antigravity://file/%f:%l",
}

// SetEditor selects a known editor by name (e.g. "vscode") and reports
// whether the name is known. Unknown names are ignored.
func (l *EditorLinks) SetEditor(editor string) bool {
	template, ok := EditorTemplates[editor]
	if ok {
		l.SetTemplate(template, false)
	}
	return ok
}

// SetTemplate sets a custom link template. %f is replaced by the file and
// %l by the line.
func (l *EditorLinks) SetTemplate(template string, useAjax bool) {
	l.template = template
	l.ajax = useAjax
}

// Template returns the link template; it is empty when no editor is set.
func (l EditorLinks) Template() string {
	return l.template
}

// Enabled reports whether an editor is configured.
func (l EditorLinks) Enabled() bool {
	return l.template != ""
}

// SetReplacements maps paths on the server to local paths, e.g. /var/www/
// to /home/me/project/. The first matching prefix wins.
func (l *EditorLinks) SetReplacements(replacements []PathMapping) {
	l.replacements = append([]PathMapping(nil), replacements...)
}

// AddReplacement adds a path mapping, replacing an earlier one for the same
// server path.
func (l *EditorLinks) AddReplacement(remote, local string) {
	kept := make([]PathMapping, 0, len(l.replacements)+1)
	for _, r := range l.replacements {
		if r.Remote != remote {
			kept = append(kept, r)
		}
	}
	l.replacements = append(kept, PathMapping{Remote: remote, Local: local})
}

// Replacements returns the configured path mappings.
func (l EditorLinks) Replacements() []PathMapping {
	return append([]PathMapping(nil), l.replacements...)
}

// resolvePath returns the absolute path of an existing file with symlinks
// resolved, or the path unchanged when the file does not exist.
func resolvePath(file string) string {
	abs, err := filepath.Abs(file)
	if err != nil {
		return file
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return file
	}
	return resolved
}

func (l EditorLinks) replacement(file string) (PathMapping, bool) {
	for _, r := range l.replacements {
		if strings.HasPrefix(file, r.Remote) {
			return r, true
		}
	}
	return PathMapping{}, false
}

// NormalizeFilePath shortens a file path by removing the configured server
// path prefix.
func (l EditorLinks) NormalizeFilePath(file string) string {
	if file == "" {
		return ""
	}
	file = resolvePath(file)
	if r, ok := l.replacement(file); ok {
		file = file[len(r.Remote):]
	}
	return strings.TrimLeft(strings.ReplaceAll(file, `\`, "/"), "/")
}

// Link builds the link data for a file. The second result is false when no
// editor is configured. A line of zero or less means the line is unknown.
func (l EditorLinks) Link(file string, line int) (Object, bool) {
	if file == "" || l.template == "" {
		return nil, false
	}
	file = resolvePath(file)
	normalized, hasNormalized := "", false
	if r, ok := l.replacement(file); ok {
		normalized, hasNormalized = file[len(r.Remote):], true
		file = r.Local + normalized
	}
	urlLine, shownLine := "1", "?"
	if line > 0 {
		urlLine = strconv.Itoa(line)
		shownLine = urlLine
	}
	url := strings.ReplaceAll(l.template, "%f", rawURLEncode(strings.ReplaceAll(file, `\`, "/")))
	url = strings.ReplaceAll(url, "%l", urlLine)
	link := Object{
		{Key: "url", Value: url},
		{Key: "ajax", Value: l.ajax},
		{Key: "filename", Value: basename(file)},
		{Key: "line", Value: shownLine},
	}
	if hasNormalized {
		link.Set("path", normalized)
	}
	return link, true
}

// linkValue returns the link data, or nil (encoded as null) without an editor.
func (l EditorLinks) linkValue(file string, line int) any {
	if link, ok := l.Link(file, line); ok {
		return link
	}
	return nil
}
