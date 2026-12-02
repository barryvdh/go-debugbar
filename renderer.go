package debugbar

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// RelativeTo selects what asset paths are made relative to.
type RelativeTo int

const (
	// RelativeToPath makes assets relative to the base path: the results can
	// be read with [JavascriptRenderer.DumpAssets].
	RelativeToPath RelativeTo = iota
	// RelativeToURL makes assets relative to the base URL: the results can
	// be used in HTML.
	RelativeToURL
)

// AssetList holds the assets needed to show the debug bar.
type AssetList struct {
	CSS        []string
	JS         []string
	InlineCSS  []string
	InlineJS   []string
	InlineHead []string
}

type control struct {
	name string
	// options is nil for a disabled control.
	options Object
}

type rendererSettings struct {
	baseURL                         string
	basePath                        string
	includeCSSVendors               bool
	includeJSVendors                bool
	disabledVendors                 []string
	useDistFiles                    bool
	additionalAssets                []Assets
	javascriptClass                 string
	variableName                    string
	theme                           string
	hideEmptyTabs                   *bool
	spaNavigationEvents             []string
	initializeConstructor           bool
	initializeControls              bool
	controls                        []control
	ignoredCollectors               []string
	ajaxHandlerClass                string
	ajaxHandlerBindToFetch          bool
	ajaxHandlerBindToXHR            bool
	ajaxHandlerAutoShow             bool
	ajaxHandlerEnableTab            bool
	ajaxHandlerCaptureStreamed      bool
	ajaxHandlerStreamedContentTypes []string
	deferDatasets                   bool
	openHandlerClass                string
	openHandlerURL                  string
	assetHandlerURL                 string
	cspNonce                        string
}

// JavascriptRenderer renders the debug bar using the client side JavaScript
// implementation. It generates all the needed initialization code of
// controls.
//
// The renderer only holds settings, so one instance can be shared by all
// requests. It is safe for concurrent use; setters return the renderer so
// calls can be chained.
type JavascriptRenderer struct {
	mu sync.RWMutex
	s  rendererSettings
}

// NewJavascriptRenderer creates a renderer with the default settings.
func NewJavascriptRenderer() *JavascriptRenderer {
	return &JavascriptRenderer{s: rendererSettings{
		includeCSSVendors:      true,
		includeJSVendors:       true,
		useDistFiles:           true,
		javascriptClass:        "PhpDebugBar.DebugBar",
		variableName:           "phpdebugbar",
		spaNavigationEvents:    []string{"livewire:navigated", "turbo:load", "htmx:afterSettle"},
		initializeConstructor:  true,
		initializeControls:     true,
		ajaxHandlerClass:       "PhpDebugBar.AjaxHandler",
		ajaxHandlerBindToFetch: true,
		ajaxHandlerBindToXHR:   true,
		ajaxHandlerAutoShow:    true,
		openHandlerClass:       "PhpDebugBar.OpenHandler",
	}}
}

func (r *JavascriptRenderer) set(change func(s *rendererSettings)) *JavascriptRenderer {
	r.mu.Lock()
	defer r.mu.Unlock()
	change(&r.s)
	return r
}

// settings returns a snapshot. Slices in it are never modified in place.
func (r *JavascriptRenderer) settings() rendererSettings {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.s
}

// SetUseDistFiles sets whether the minified bundle is used instead of the
// individual files. It is on by default.
func (r *JavascriptRenderer) SetUseDistFiles(enabled bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.useDistFiles = enabled })
}

// SetTheme sets the theme of the bar: "auto", "light" or "dark".
func (r *JavascriptRenderer) SetTheme(theme string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.theme = theme })
}

// SetHideEmptyTabs sets whether tabs without data are hidden.
func (r *JavascriptRenderer) SetHideEmptyTabs(hide bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.hideEmptyTabs = &hide })
}

// SetSPANavigationEvents sets the browser events after which the bar
// re-attaches itself (for SPA-like navigation).
func (r *JavascriptRenderer) SetSPANavigationEvents(events []string) *JavascriptRenderer {
	events = slices.Clone(events)
	return r.set(func(s *rendererSettings) { s.spaNavigationEvents = events })
}

// SetAjaxHandlerClass sets the class name of the ajax handler; an empty
// name disables it.
func (r *JavascriptRenderer) SetAjaxHandlerClass(className string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.ajaxHandlerClass = className })
}

// SetBindAjaxHandlerToFetch sets whether fetch() requests are picked up.
func (r *JavascriptRenderer) SetBindAjaxHandlerToFetch(enabled bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.ajaxHandlerBindToFetch = enabled })
}

// SetBindAjaxHandlerToXHR sets whether XMLHttpRequest requests are picked up.
func (r *JavascriptRenderer) SetBindAjaxHandlerToXHR(enabled bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.ajaxHandlerBindToXHR = enabled })
}

// SetAjaxHandlerAutoShow sets whether the bar switches to the dataset of a
// new ajax request.
func (r *JavascriptRenderer) SetAjaxHandlerAutoShow(enabled bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.ajaxHandlerAutoShow = enabled })
}

// SetAjaxHandlerEnableTab adds a tab listing the ajax requests.
func (r *JavascriptRenderer) SetAjaxHandlerEnableTab(enabled bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.ajaxHandlerEnableTab = enabled })
}

// SetAjaxHandlerCaptureStreamed loads data for streamed responses (which
// cannot carry headers) by correlation id.
func (r *JavascriptRenderer) SetAjaxHandlerCaptureStreamed(enabled bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.ajaxHandlerCaptureStreamed = enabled })
}

// SetAjaxHandlerStreamedContentTypes sets the content types that are
// treated as streamed responses; nil keeps the frontend's defaults.
func (r *JavascriptRenderer) SetAjaxHandlerStreamedContentTypes(types []string) *JavascriptRenderer {
	types = slices.Clone(types)
	return r.set(func(s *rendererSettings) { s.ajaxHandlerStreamedContentTypes = types })
}

// SetDeferDatasets loads datasets through the open handler instead of
// embedding them in the page.
func (r *JavascriptRenderer) SetDeferDatasets(enabled bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.deferDatasets = enabled })
}

// SetOpenHandlerURL sets the URL of the open handler; an empty URL disables it.
func (r *JavascriptRenderer) SetOpenHandlerURL(url string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.openHandlerURL = url })
}

// SetAssetHandlerURL sets the URL of the asset handler. When set, assets
// are loaded from it.
func (r *JavascriptRenderer) SetAssetHandlerURL(url string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.assetHandlerURL = url })
}

// SetCSPNonce sets the nonce added to the generated script and style tags.
func (r *JavascriptRenderer) SetCSPNonce(nonce string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.cspNonce = nonce })
}

// SetBaseURL sets the URL the asset files are served from by your own web
// server; see [Resources].
func (r *JavascriptRenderer) SetBaseURL(url string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.baseURL = url })
}

// SetBasePath sets the directory to read the asset files from instead of
// the bundled copies.
func (r *JavascriptRenderer) SetBasePath(path string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.basePath = path })
}

// SetInitialization sets whether the constructor and the controls are part
// of the initialization code.
func (r *JavascriptRenderer) SetInitialization(constructor, controls bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) {
		s.initializeConstructor, s.initializeControls = constructor, controls
	})
}

// SetIncludeVendors sets whether vendor CSS and JavaScript are included.
func (r *JavascriptRenderer) SetIncludeVendors(css, js bool) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) {
		s.includeCSSVendors, s.includeJSVendors = css, js
	})
}

// DisableVendor excludes a single vendor ("highlightjs" or "sql-formatter").
func (r *JavascriptRenderer) DisableVendor(name string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) {
		s.disabledVendors = append(slices.Clone(s.disabledVendors), name)
	})
}

// SetJavascriptClass sets the JavaScript class name of the debug bar.
func (r *JavascriptRenderer) SetJavascriptClass(className string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.javascriptClass = className })
}

// SetVariableName sets the name of the JavaScript variable holding the
// debug bar.
func (r *JavascriptRenderer) SetVariableName(name string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.variableName = name })
}

// SetOpenHandlerClass sets the JavaScript class name of the open handler.
func (r *JavascriptRenderer) SetOpenHandlerClass(className string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) { s.openHandlerClass = className })
}

// VariableName returns the name of the JavaScript variable holding the
// debug bar.
func (r *JavascriptRenderer) VariableName() string {
	return r.settings().variableName
}

// OpenHandlerURL returns the URL of the open handler; it is empty when the
// open handler is disabled.
func (r *JavascriptRenderer) OpenHandlerURL() string {
	return r.settings().openHandlerURL
}

// AssetHandlerURL returns the URL of the asset handler, if set.
func (r *JavascriptRenderer) AssetHandlerURL() string {
	return r.settings().assetHandlerURL
}

// AddControl adds a control (tab or indicator) to the bar.
//
// Options are given as a map or an [Object]: icon, tooltip, widget, tab,
// indicator, map, default, position, order. At least one of icon, widget,
// tab or indicator is needed.
func (r *JavascriptRenderer) AddControl(name string, options any) error {
	opts, _ := ToValue(options).(Object)
	if !opts.Has("icon") && !opts.Has("widget") && !opts.Has("tab") && !opts.Has("indicator") {
		return fmt.Errorf("Not enough options for control '%s'", name)
	}
	r.setControl(name, opts)
	return nil
}

// DisableControl disables a control, including one provided by a collector.
func (r *JavascriptRenderer) DisableControl(name string) *JavascriptRenderer {
	r.setControl(name, nil)
	return r
}

func (r *JavascriptRenderer) setControl(name string, options Object) {
	r.set(func(s *rendererSettings) {
		s.controls = putControl(slices.Clone(s.controls), control{name, options})
	})
}

func putControl(controls []control, c control) []control {
	for i := range controls {
		if controls[i].name == c.name {
			controls[i].options = c.options
			return controls
		}
	}
	return append(controls, c)
}

// IgnoreCollector ignores a collector: its controls and assets are left out.
func (r *JavascriptRenderer) IgnoreCollector(name string) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) {
		s.ignoredCollectors = append(slices.Clone(s.ignoredCollectors), name)
	})
}

// AddAssets adds extra assets to load with the debug bar.
func (r *JavascriptRenderer) AddAssets(assets Assets) *JavascriptRenderer {
	return r.set(func(s *rendererSettings) {
		s.additionalAssets = append(slices.Clone(s.additionalAssets), assets)
	})
}

func isAbsolute(uri string) bool {
	if strings.HasPrefix(uri, "/") {
		return true
	}
	scheme := 0
	for scheme < len(uri) && (uri[scheme]|0x20 >= 'a' && uri[scheme]|0x20 <= 'z') {
		scheme++
	}
	rest := uri[scheme:]
	return (scheme > 0 && strings.HasPrefix(rest, "://")) ||
		(scheme == 1 && (strings.HasPrefix(rest, ":/") || strings.HasPrefix(rest, `:\`)))
}

// relative makes uri relative to root, unless the root is empty or the uri
// is absolute.
func relative(uri, root string, hasRoot bool) string {
	if !hasRoot || isAbsolute(uri) {
		return uri
	}
	return strings.TrimRight(root, "/") + "/" + uri
}

func relativeAll(uris []string, root string, hasRoot bool) []string {
	out := make([]string, len(uris))
	for i, uri := range uris {
		out[i] = relative(uri, root, hasRoot)
	}
	return out
}

func dedupe(items []string) []string {
	seen := make(map[string]bool, len(items))
	out := items[:0]
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

// Assets returns the list of asset files and inline assets.
func (r *JavascriptRenderer) Assets(bar *DebugBar, relativeTo RelativeTo) AssetList {
	s := r.settings()
	return s.assets(bar, relativeTo)
}

func (s *rendererSettings) assets(bar *DebugBar, relativeTo RelativeTo) AssetList {
	css := slices.Clone(cssFiles)
	var js []string
	if s.includeJSVendors {
		for _, v := range jsVendors {
			if !slices.Contains(s.disabledVendors, v.name) {
				js = append(js, v.file)
			}
		}
	}
	js = append(js, jsFiles...)

	if s.useDistFiles {
		inDist := func(file string) bool { return distIncluded[file] }
		css = append([]string{"dist/debugbar.min.css"}, slices.DeleteFunc(css, inDist)...)
		js = append([]string{"dist/debugbar.min.js"}, slices.DeleteFunc(js, inDist)...)
	}

	root, hasRoot := s.basePath, s.basePath != ""
	if relativeTo == RelativeToURL {
		root, hasRoot = s.baseURL, s.baseURL != ""
	}
	list := AssetList{
		CSS: relativeAll(css, root, hasRoot),
		JS:  relativeAll(js, root, hasRoot),
	}

	additional := slices.Clone(s.additionalAssets)
	needsVardumper := false
	for _, collector := range bar.Collectors() {
		if slices.Contains(s.ignoredCollectors, collector.Name()) {
			continue
		}
		if provider, ok := collector.(AssetProvider); ok {
			if assets := provider.Assets(); assets != nil {
				additional = append(additional, *assets)
			}
		}
		if configurable, ok := collector.(Configurable); ok && configurable.Base().Formatter().IsJSON() {
			needsVardumper = true
		}
	}
	if needsVardumper {
		additional = append(additional, Assets{CSS: []string{"vardumper.css"}, JS: []string{"vardumper.js"}})
	}

	for _, assets := range additional {
		root, hasRoot := s.basePath, s.basePath != ""
		if assets.BasePath != "" {
			root, hasRoot = relative(assets.BasePath, s.basePath, s.basePath != ""), true
		}
		if relativeTo == RelativeToURL {
			root = relative(assets.BaseURL, s.baseURL, s.baseURL != "")
			hasRoot = root != ""
		}
		inDist := func(asset string) bool {
			return s.useDistFiles && assets.BasePath == "" && distIncluded[asset]
		}
		for _, asset := range assets.CSS {
			if !inDist(asset) {
				list.CSS = append(list.CSS, relative(asset, root, hasRoot))
			}
		}
		for _, asset := range assets.JS {
			if !inDist(asset) {
				list.JS = append(list.JS, relative(asset, root, hasRoot))
			}
		}
		list.InlineCSS = append(list.InlineCSS, assets.InlineCSS...)
		list.InlineJS = append(list.InlineJS, assets.InlineJS...)
		list.InlineHead = append(list.InlineHead, assets.InlineHead...)
	}

	list.CSS = dedupe(list.CSS)
	list.JS = dedupe(list.JS)
	return list
}

func (s *rendererSettings) readAsset(file string) (string, error) {
	if s.basePath == "" {
		if content, ok := BundledAsset(file); ok {
			return content, nil
		}
	}
	content, err := os.ReadFile(file)
	if err != nil {
		return "", fmt.Errorf("debugbar: unable to read asset %q: %w", file, err)
	}
	return string(content), nil
}

func (s *rendererSettings) dumpAssets(files, content []string) (string, error) {
	var b strings.Builder
	for _, file := range files {
		asset, err := s.readAsset(file)
		if err != nil {
			return "", err
		}
		b.WriteString(asset)
		b.WriteByte('\n')
	}
	for _, item := range content {
		b.WriteString(item)
		b.WriteByte('\n')
	}
	return b.String(), nil
}

// DumpAssets concatenates asset files (as returned for [RelativeToPath])
// and inline content.
func (r *JavascriptRenderer) DumpAssets(files, content []string) (string, error) {
	s := r.settings()
	return s.dumpAssets(files, content)
}

// DumpCSSAssets returns all CSS needed by the debug bar.
func (r *JavascriptRenderer) DumpCSSAssets(bar *DebugBar) (string, error) {
	s := r.settings()
	assets := s.assets(bar, RelativeToPath)
	return s.dumpAssets(assets.CSS, assets.InlineCSS)
}

// DumpJSAssets returns all JavaScript needed by the debug bar.
func (r *JavascriptRenderer) DumpJSAssets(bar *DebugBar) (string, error) {
	s := r.settings()
	assets := s.assets(bar, RelativeToPath)
	return s.dumpAssets(assets.JS, assets.InlineJS)
}

// DumpHeadAssets returns the inline HTML that belongs in the head.
func (r *JavascriptRenderer) DumpHeadAssets(bar *DebugBar) (string, error) {
	s := r.settings()
	return s.dumpAssets(nil, s.assets(bar, RelativeToPath).InlineHead)
}

func (s *rendererSettings) nonceAttribute() string {
	if s.cspNonce == "" {
		return ""
	}
	return ` nonce="` + htmlEscape(s.cspNonce) + `"`
}

// RenderHead renders the HTML to include in the head: stylesheets and
// scripts.
//
// Assets are loaded from the asset handler URL when set, otherwise from the
// base URL when set. With neither, they are inlined into the page so the
// debug bar works without any routes.
func (r *JavascriptRenderer) RenderHead(bar *DebugBar) string {
	s := r.settings()
	return s.renderHead(bar)
}

func (s *rendererSettings) renderHead(bar *DebugBar) string {
	nonce := s.nonceAttribute()
	paths := s.assets(bar, RelativeToPath)
	var cssURLs, jsURLs, inlineCSS, inlineJS []string

	switch {
	case s.assetHandlerURL != "":
		separator := "?"
		if strings.Contains(s.assetHandlerURL, "?") {
			separator = "&"
		}
		version := func(files []string) string {
			content, _ := s.dumpAssets(files, nil)
			return hashHex([]byte(content))
		}
		cssURLs = []string{s.assetHandlerURL + separator + "type=css&v=" + version(paths.CSS)}
		jsURLs = []string{s.assetHandlerURL + separator + "type=js&v=" + version(paths.JS)}
	case s.baseURL != "":
		urls := s.assets(bar, RelativeToURL)
		cssURLs, jsURLs = urls.CSS, urls.JS
	default:
		css, _ := s.dumpAssets(paths.CSS, nil)
		js, _ := s.dumpAssets(paths.JS, nil)
		inlineCSS = []string{strings.ReplaceAll(css, "</style", `<\/style`)}
		inlineJS = []string{strings.ReplaceAll(js, "</script", `<\/script`)}
	}
	inlineCSS = append(inlineCSS, paths.InlineCSS...)
	inlineJS = append(inlineJS, paths.InlineJS...)

	var b strings.Builder
	for _, url := range cssURLs {
		b.WriteString(`<link rel="stylesheet" type="text/css"` + nonce + ` href="` + url + "\">\n")
	}
	for _, content := range inlineCSS {
		b.WriteString("<style" + nonce + ">" + content + "</style>\n")
	}
	for _, url := range jsURLs {
		b.WriteString(`<script type="text/javascript"` + nonce + ` src="` + url + "\"></script>\n")
	}
	for _, content := range inlineJS {
		b.WriteString(`<script type="text/javascript"` + nonce + ">" + content + "</script>\n")
	}
	for _, content := range paths.InlineHead {
		if nonce != "" {
			content = addNonce(content, nonce)
		}
		b.WriteString(content)
		b.WriteByte('\n')
	}
	return b.String()
}

// InjectInHTMLResponse injects the debug bar before the closing body tag of
// an HTML document, or appends it when there is none. With withHead the
// stylesheets and scripts of [JavascriptRenderer.RenderHead] are included.
func (r *JavascriptRenderer) InjectInHTMLResponse(bar *DebugBar, content string, withHead bool) string {
	s := r.settings()
	widget := "<!-- Debugbar Widget -->\n"
	if withHead {
		widget += s.renderHead(bar)
	}
	widget += s.render(bar, true, true)
	if pos := lastIndexFold(content, "</body>"); pos >= 0 {
		return content[:pos] + widget + content[pos:]
	}
	return content + widget
}

// lastIndexFold returns the last index of an ASCII substring, ignoring case.
func lastIndexFold(s, substr string) int {
	for i := len(s) - len(substr); i >= 0; i-- {
		if strings.EqualFold(s[i:i+len(substr)], substr) {
			return i
		}
	}
	return -1
}

// Render returns the code needed to display the debug bar.
//
// AJAX requests should not initialize the bar again; pass false for
// initialize to only add their dataset. With renderStackedData the data
// stacked in the session is added too, and removed from the session.
func (r *JavascriptRenderer) Render(bar *DebugBar, initialize, renderStackedData bool) string {
	s := r.settings()
	return s.render(bar, initialize, renderStackedData)
}

func (s *rendererSettings) render(bar *DebugBar, initialize, renderStackedData bool) string {
	js := ""
	if initialize {
		js = s.jsInitializationCode(bar)
	}

	var loadJS strings.Builder
	if renderStackedData && bar.HasStackedData() {
		for _, dataset := range bar.StackedData(true) {
			loadJS.WriteString(s.datasetCode(dataset.ID, dataset.Data, "(stacked)", false))
		}
	}
	suffix := "(ajax)"
	if initialize {
		suffix = ""
	}
	data := bar.Data()
	loadJS.WriteString(s.datasetCode(bar.CurrentRequestID(), data, suffix, true))

	return `<script type="text/javascript"` + s.nonceAttribute() + `>
(function () {
    function renderDebugbar() {
` + js + `loadDebugbarData();
    };
    function loadDebugbarData() {
` + loadJS.String() + `    };
    if (window.PhpDebugBar?.instance) {
        window.PhpDebugBar.instance.appendTo(document.body);
        loadDebugbarData();
    } else if (document.readyState === 'loading') {
        document.addEventListener('DOMContentLoaded', renderDebugbar, { once: true });
    } else {
        renderDebugbar();
    }
})();
</script>`
}

func (s *rendererSettings) jsInitializationCode(bar *DebugBar) string {
	name := s.variableName
	var b strings.Builder
	if s.initializeConstructor {
		options := Object{}
		if s.theme != "" {
			options.Set("theme", s.theme)
		}
		if s.hideEmptyTabs != nil {
			options.Set("hideEmptyTabs", *s.hideEmptyTabs)
		}
		options.Set("spaNavigationEvents", ToValue(s.spaNavigationEvents))
		fmt.Fprintf(&b, "const %s = new %s(%s);\n", name, s.javascriptClass, jsJSON(options))
	}
	if s.initializeControls {
		b.WriteString(s.jsControlsDefinitionCode(bar))
	}
	if s.ajaxHandlerClass != "" {
		fmt.Fprintf(&b, "%s.ajaxHandler = new %s(%s, undefined, %t);\n", name, s.ajaxHandlerClass, name, s.ajaxHandlerAutoShow)
		if s.ajaxHandlerCaptureStreamed {
			fmt.Fprintf(&b, "%s.ajaxHandler.captureStreamed = true;\n", name)
			if s.ajaxHandlerStreamedContentTypes != nil {
				fmt.Fprintf(&b, "%s.ajaxHandler.streamedContentTypes = %s;\n", name, jsJSON(s.ajaxHandlerStreamedContentTypes))
			}
		}
		if s.ajaxHandlerBindToFetch {
			fmt.Fprintf(&b, "%s.ajaxHandler.bindToFetch();\n", name)
		}
		if s.ajaxHandlerBindToXHR {
			fmt.Fprintf(&b, "%s.ajaxHandler.bindToXHR();\n", name)
		}
	}
	if s.openHandlerURL != "" {
		fmt.Fprintf(&b, "%s.setOpenHandler(new %s(%s));\n", name, s.openHandlerClass, jsJSON(Object{{Key: "url", Value: s.openHandlerURL}}))
	}
	fmt.Fprintf(&b, "window.PhpDebugBar.instance = %s;\n", name)
	fmt.Fprintf(&b, "window.%s = %s;\n", name, name)
	return b.String()
}

// excludedControlOptions are handled by the renderer instead of being
// passed to the JavaScript control.
var excludedControlOptions = []string{"indicator", "tab", "map", "default", "widget", "position"}

// jsControlsDefinitionCode returns the JavaScript that registers all controls.
func (s *rendererSettings) jsControlsDefinitionCode(bar *DebugBar) string {
	name := s.variableName

	// Collector widgets first; controls set on the renderer override them in place
	var controls []control
	for _, collector := range bar.Collectors() {
		renderable, ok := collector.(Renderable)
		if !ok || slices.Contains(s.ignoredCollectors, collector.Name()) {
			continue
		}
		for _, widget := range renderable.Widgets() {
			options, _ := ToValue(widget.Options).(Object)
			controls = putControl(controls, control{widget.Name, options})
		}
	}
	for _, c := range s.controls {
		controls = putControl(controls, c)
	}
	order := func(c control) float64 {
		n, _ := toFloat(c.options.Get("order"))
		return n
	}
	sort.SliceStable(controls, func(i, j int) bool {
		return order(controls[i]) < order(controls[j])
	})

	var b strings.Builder
	var dataMap []string
	for _, c := range controls {
		if c.options == nil {
			continue
		}
		class := func(key string) (string, bool) {
			value, ok := c.options.Get(key).(string)
			return value, ok
		}
		opts := Object{}
		for _, m := range c.options {
			if !slices.Contains(excludedControlOptions, m.Key) {
				opts = append(opts, m)
			}
		}
		nameJSON := jsJSON(c.name)
		tab, hasTab := class("tab")
		widget, hasWidget := class("widget")
		indicator, hasIndicator := class("indicator")
		switch {
		case hasTab || hasWidget:
			if !opts.Has("title") {
				opts.Set("title", ucfirst(strings.ReplaceAll(c.name, "_", " ")))
			}
			if !hasTab {
				tab = "PhpDebugBar.DebugBar.Tab"
			}
			inner := jsJSON(opts)
			inner = inner[1 : len(inner)-1]
			if hasWidget {
				inner += `, "widget": new ` + widget + "()"
			}
			fmt.Fprintf(&b, "%s.addTab(%s, new %s({%s}));\n", name, nameJSON, tab, inner)
		case hasIndicator || c.options.Has("icon"):
			if !hasIndicator {
				indicator = "PhpDebugBar.DebugBar.Indicator"
			}
			position, ok := class("position")
			if !ok {
				position = "right"
			}
			fmt.Fprintf(&b, "%s.addIndicator(%s, new %s(%s), %s);\n", name, nameJSON, indicator, jsJSON(opts), jsJSON(position))
		}
		if mapping, ok := class("map"); ok {
			// The default is a JavaScript expression
			switch def := c.options.Get("default").(type) {
			case nil:
			case string:
				dataMap = append(dataMap, nameJSON+": ["+jsJSON(mapping)+", "+def+"]")
			default:
				dataMap = append(dataMap, nameJSON+": ["+jsJSON(mapping)+", "+encodeString(def)+"]")
			}
		}
	}
	fmt.Fprintf(&b, "%s.setDataMap({\n%s\n});\n", name, strings.Join(dataMap, ",\n"))
	fmt.Fprintf(&b, "%s.restoreState();\n", name)
	if s.ajaxHandlerEnableTab {
		fmt.Fprintf(&b, "%s.enableAjaxHandlerTab();\n", name)
	}
	return b.String()
}

// datasetCode returns the JavaScript that adds a dataset to the bar, or
// that loads it through the open handler when datasets are deferred.
func (s *rendererSettings) datasetCode(requestID string, data Object, suffix string, show bool) string {
	if s.deferDatasets {
		return "window." + s.variableName + ".loadDataSet(" + jsJSON(requestID) + ", " + jsJSON(suffix) + ", null, " + strconv.FormatBool(show) + ");\n"
	}
	return "window." + s.variableName + ".addDataSet(" + jsJSON(data) + ", " + jsJSON(requestID) + ", " + jsJSON(suffix) + ", " + strconv.FormatBool(show) + ");\n"
}

// scriptEscaper escapes the characters that could end a script tag or a
// string literal early, as upper case unicode escapes.
var scriptEscaper = strings.NewReplacer(
	"<", unicodeEscape('<'),
	">", unicodeEscape('>'),
	"&", unicodeEscape('&'),
	"'", unicodeEscape('\''),
)

func unicodeEscape(r rune) string {
	return fmt.Sprintf("%c%c%04X", '\\', 'u', r)
}

// jsJSON encodes JSON so it is safe to embed inside a script tag. The line
// separators U+2028 and U+2029 are already escaped by the encoder.
func jsJSON(v any) string {
	return scriptEscaper.Replace(encodeString(v))
}

// addNonce adds a nonce attribute to script and style tags that have none.
func addNonce(content, nonce string) string {
	lower := asciiLower(content)
	var b strings.Builder
	pos := 0
	for {
		found := strings.IndexByte(lower[pos:], '<')
		if found < 0 {
			break
		}
		start := pos + found
		tag := ""
		for _, candidate := range []string{"<script", "<style"} {
			if strings.HasPrefix(lower[start:], candidate) {
				tag = candidate
				break
			}
		}
		if tag == "" {
			b.WriteString(content[pos : start+1])
			pos = start + 1
			continue
		}
		tagEnd := start + len(tag)
		closing := len(lower)
		if i := strings.IndexByte(lower[tagEnd:], '>'); i >= 0 {
			closing = tagEnd + i
		}
		b.WriteString(content[pos:tagEnd])
		if !strings.Contains(lower[tagEnd:closing], "nonce=") {
			b.WriteString(nonce)
		}
		pos = tagEnd
	}
	b.WriteString(content[pos:])
	return b.String()
}
