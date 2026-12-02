package debugbar

import (
	"embed"
	"io/fs"
)

//go:embed all:resources
var resources embed.FS

// Resources returns the frontend files shipped with this package (CSS,
// JavaScript and vendor files), for applications that serve them on their
// own; see [JavascriptRenderer.SetBaseURL].
func Resources() fs.FS {
	sub, err := fs.Sub(resources, "resources")
	if err != nil {
		panic(err) // the directory is embedded, so this cannot happen
	}
	return sub
}

// BundledAsset returns the content of a frontend file shipped with this
// package, e.g. "dist/debugbar.min.js".
func BundledAsset(path string) (string, bool) {
	if !fs.ValidPath(path) {
		return "", false
	}
	content, err := resources.ReadFile("resources/" + path)
	if err != nil {
		return "", false
	}
	return string(content), true
}

// distIncluded lists the files that are part of the minified dist bundle.
var distIncluded = map[string]bool{
	"vendor/highlightjs/highlight.pack.js":      true,
	"vendor/sql-formatter/sql-formatter.min.js": true,
	"debugbar.js":                   true,
	"icons.css":                     true,
	"debugbar.css":                  true,
	"widgets.js":                    true,
	"widgets.css":                   true,
	"openhandler.js":                true,
	"openhandler.css":               true,
	"widgets/mails/widget.css":      true,
	"widgets/mails/widget.js":       true,
	"widgets/sqlqueries/widget.css": true,
	"widgets/sqlqueries/widget.js":  true,
	"widgets/templates/widget.css":  true,
	"widgets/templates/widget.js":   true,
	"widgets/http/widget.js":        true,
	"highlight.css":                 true,
	"vardumper.js":                  true,
	"vardumper.css":                 true,
}

var (
	cssFiles = []string{"debugbar.css", "icons.css", "widgets.css", "openhandler.css", "highlight.css"}
	jsFiles  = []string{"debugbar.js", "widgets.js", "openhandler.js"}
)

type vendor struct {
	name string
	file string
}

var jsVendors = []vendor{
	{"highlightjs", "vendor/highlightjs/highlight.pack.js"},
	{"sql-formatter", "vendor/sql-formatter/sql-formatter.min.js"},
}
