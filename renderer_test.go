package debugbar_test

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	debugbar "github.com/barryvdh/go-debugbar"
)

type widgetCollector struct{}

func (widgetCollector) Name() string { return "mock" }

func (widgetCollector) Collect() any {
	return map[string]any{"foo": "</script><b>&'"}
}

func (widgetCollector) Widgets() []debugbar.Widget {
	return []debugbar.Widget{
		{Name: "mock", Options: debugbar.Object{
			{Key: "icon", Value: "box"},
			{Key: "widget", Value: "MockWidget"},
			{Key: "map", Value: "mock"},
			{Key: "default", Value: "{}"},
		}},
		{Name: "mock:badge", Options: debugbar.Object{
			{Key: "map", Value: "mock.count"},
			{Key: "default", Value: 0},
		}},
		{Name: "mock_indicator", Options: debugbar.Object{
			{Key: "icon", Value: "flag"},
			{Key: "tooltip", Value: "It's mocked"},
			{Key: "map", Value: "mock.foo"},
			{Key: "default", Value: "''"},
			{Key: "position", Value: "left"},
		}},
	}
}

func (widgetCollector) Assets() *debugbar.Assets {
	return &debugbar.Assets{
		CSS:        []string{"mock.css"},
		JS:         []string{"mock.js"},
		BasePath:   "/mock/path",
		BaseURL:    "/mock/url",
		InlineCSS:  []string{".mock{}"},
		InlineJS:   []string{"var mock;"},
		InlineHead: []string{"<script>head()</script>"},
	}
}

func mockBar(t *testing.T) *debugbar.DebugBar {
	bar := debugbar.New()
	must(t, bar.AddCollector(widgetCollector{}))
	return bar
}

func sameStrings(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %v\nwant %v", got, want)
	}
}

func contains(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Fatalf("missing:\n%s\nin:\n%s", needle, haystack)
	}
}

func notContains(t *testing.T, haystack, needle string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Fatalf("unexpected:\n%s\nin:\n%s", needle, haystack)
	}
}

func TestDistAssetsByDefault(t *testing.T) {
	assets := debugbar.NewJavascriptRenderer().Assets(debugbar.New(), debugbar.RelativeToPath)
	sameStrings(t, assets.CSS, "dist/debugbar.min.css")
	sameStrings(t, assets.JS, "dist/debugbar.min.js")
}

func TestSourceAssetsAndVendors(t *testing.T) {
	renderer := debugbar.NewJavascriptRenderer().SetUseDistFiles(false).SetBaseURL("/assets/")
	bar := debugbar.New()
	must(t, bar.AddCollector(debugbar.NewQueryCollector("")))

	assets := renderer.Assets(bar, debugbar.RelativeToURL)
	sameStrings(t, assets.CSS,
		"/assets/debugbar.css",
		"/assets/icons.css",
		"/assets/widgets.css",
		"/assets/openhandler.css",
		"/assets/highlight.css",
		"/assets/widgets/sqlqueries/widget.css",
		"/assets/vardumper.css",
	)
	sameStrings(t, assets.JS,
		"/assets/vendor/highlightjs/highlight.pack.js",
		"/assets/vendor/sql-formatter/sql-formatter.min.js",
		"/assets/debugbar.js",
		"/assets/widgets.js",
		"/assets/openhandler.js",
		"/assets/widgets/sqlqueries/widget.js",
		"/assets/vardumper.js",
	)

	renderer.DisableVendor("highlightjs")
	if js := renderer.Assets(bar, debugbar.RelativeToURL).JS; js[0] != "/assets/vendor/sql-formatter/sql-formatter.min.js" {
		t.Fatal(js)
	}
	renderer.SetIncludeVendors(true, false)
	if js := renderer.Assets(bar, debugbar.RelativeToURL).JS; js[0] != "/assets/debugbar.js" {
		t.Fatal(js)
	}

	// Bundled files can be dumped without touching the disk
	css, err := renderer.DumpCSSAssets(bar)
	must(t, err)
	contains(t, css, "phpdebugbar")
	js, err := renderer.DumpJSAssets(bar)
	must(t, err)
	contains(t, js, "PhpDebugBar")
}

func TestCollectorAssets(t *testing.T) {
	renderer := debugbar.NewJavascriptRenderer()
	bar := mockBar(t)
	paths := renderer.Assets(bar, debugbar.RelativeToPath)
	sameStrings(t, paths.CSS, "dist/debugbar.min.css", "/mock/path/mock.css")
	sameStrings(t, paths.JS, "dist/debugbar.min.js", "/mock/path/mock.js")
	sameStrings(t, paths.InlineCSS, ".mock{}")
	head, err := renderer.DumpHeadAssets(bar)
	must(t, err)
	if head != "<script>head()</script>\n" {
		t.Fatal(head)
	}

	renderer.SetBaseURL("/base")
	urls := renderer.Assets(bar, debugbar.RelativeToURL)
	sameStrings(t, urls.CSS, "/base/dist/debugbar.min.css", "/mock/url/mock.css")

	renderer.AddAssets(debugbar.Assets{JS: []string{"extra.js", "debugbar.js"}, BaseURL: "more"})
	sameStrings(t, renderer.Assets(bar, debugbar.RelativeToURL).JS,
		"/base/dist/debugbar.min.js", "/base/more/extra.js", "/mock/url/mock.js")
	sameStrings(t, renderer.Assets(bar, debugbar.RelativeToPath).JS,
		"dist/debugbar.min.js", "extra.js", "/mock/path/mock.js")

	renderer.IgnoreCollector("mock")
	sameStrings(t, renderer.Assets(bar, debugbar.RelativeToPath).JS, "dist/debugbar.min.js", "extra.js")
	notContains(t, renderer.Render(bar, true, true), "MockWidget")
}

func TestAssetsFromBasePath(t *testing.T) {
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "dist"), 0o777))
	must(t, os.WriteFile(filepath.Join(dir, "dist", "debugbar.min.css"), []byte(".custom{}"), 0o666))
	renderer := debugbar.NewJavascriptRenderer().SetBasePath(dir)
	css, err := renderer.DumpCSSAssets(debugbar.New())
	must(t, err)
	if css != ".custom{}\n" {
		t.Fatal(css)
	}
	if _, err := renderer.DumpJSAssets(debugbar.New()); err == nil {
		t.Fatal("expected an error for the missing file")
	}
}

func TestRenderHeadModes(t *testing.T) {
	bar := debugbar.New()
	renderer := debugbar.NewJavascriptRenderer()

	// Inlined when no URL is configured
	head := renderer.RenderHead(bar)
	if !strings.HasPrefix(head, "<style>") {
		t.Fatal(head[:100])
	}
	contains(t, head, `<script type="text/javascript">`)
	notContains(t, head, "<link")
	if n := strings.Count(head, "</script>"); n != 1 {
		t.Fatal(n)
	}

	renderer.SetBaseURL("/static/debugbar").SetCSPNonce("abc")
	want := `<link rel="stylesheet" type="text/css" nonce="abc" href="/static/debugbar/dist/debugbar.min.css">` + "\n" +
		`<script type="text/javascript" nonce="abc" src="/static/debugbar/dist/debugbar.min.js"></script>` + "\n"
	if got := renderer.RenderHead(bar); got != want {
		t.Fatal(got)
	}

	renderer.SetAssetHandlerURL("/assets?x=1")
	if renderer.AssetHandlerURL() != "/assets?x=1" {
		t.Fatal(renderer.AssetHandlerURL())
	}
	head = renderer.RenderHead(mockBar(t))
	contains(t, head, `href="/assets?x=1&type=css&v=`)
	contains(t, head, `<style nonce="abc">.mock{}</style>`)
	contains(t, head, `<script type="text/javascript" nonce="abc">var mock;</script>`)
	contains(t, head, `<script nonce="abc">head()</script>`)
}

func TestRenderFullInitialization(t *testing.T) {
	bar := mockBar(t)
	renderer := debugbar.NewJavascriptRenderer().
		SetTheme("dark").
		SetHideEmptyTabs(true).
		SetOpenHandlerURL("/open").
		SetAjaxHandlerEnableTab(true).
		SetAjaxHandlerCaptureStreamed(true).
		SetAjaxHandlerStreamedContentTypes([]string{"text/event-stream"})
	must(t, renderer.AddControl("custom", debugbar.Object{
		{Key: "icon", Value: "star"},
		{Key: "tooltip", Value: "Custom"},
		{Key: "order", Value: -1},
	}))
	if err := renderer.AddControl("invalid", map[string]any{"tooltip": "x"}); err == nil {
		t.Fatal("expected an error")
	}
	if renderer.OpenHandlerURL() != "/open" || renderer.VariableName() != "phpdebugbar" {
		t.Fatal("getters")
	}

	html := renderer.Render(bar, true, true)
	id := bar.CurrentRequestID()
	for _, expected := range []string{
		`const phpdebugbar = new PhpDebugBar.DebugBar({"theme":"dark","hideEmptyTabs":true,"spaNavigationEvents":["livewire:navigated","turbo:load","htmx:afterSettle"]});` + "\n",
		`phpdebugbar.addIndicator("custom", new PhpDebugBar.DebugBar.Indicator({"icon":"star","tooltip":"Custom","order":-1}), "right");` + "\n" +
			`phpdebugbar.addTab("mock", new PhpDebugBar.DebugBar.Tab({"icon":"box","title":"Mock", "widget": new MockWidget()}));` + "\n" +
			`phpdebugbar.addIndicator("mock_indicator", new PhpDebugBar.DebugBar.Indicator({"icon":"flag","tooltip":"It\u0027s mocked"}), "left");` + "\n",
		"phpdebugbar.setDataMap({\n" + `"mock": ["mock", {}],` + "\n" + `"mock:badge": ["mock.count", 0],` + "\n" + `"mock_indicator": ["mock.foo", '']` + "\n});\n",
		"phpdebugbar.restoreState();\nphpdebugbar.enableAjaxHandlerTab();\n",
		"phpdebugbar.ajaxHandler = new PhpDebugBar.AjaxHandler(phpdebugbar, undefined, true);\n" +
			"phpdebugbar.ajaxHandler.captureStreamed = true;\n" +
			`phpdebugbar.ajaxHandler.streamedContentTypes = ["text/event-stream"];` + "\n" +
			"phpdebugbar.ajaxHandler.bindToFetch();\nphpdebugbar.ajaxHandler.bindToXHR();\n",
		`phpdebugbar.setOpenHandler(new PhpDebugBar.OpenHandler({"url":"/open"}));` + "\n",
		"window.PhpDebugBar.instance = phpdebugbar;\nwindow.phpdebugbar = phpdebugbar;\n",
		`, "` + id + `", "", true);` + "\n",
		`"mock":{"foo":"\u003C/script\u003E\u003Cb\u003E\u0026\u0027"}`,
		"    function renderDebugbar() {\nconst phpdebugbar",
		"window.phpdebugbar = phpdebugbar;\nloadDebugbarData();\n    };\n    function loadDebugbarData() {\nwindow.phpdebugbar.addDataSet({\"__meta\":",
		"true);\n    };\n    if (window.PhpDebugBar?.instance) {\n        window.PhpDebugBar.instance.appendTo(document.body);\n        loadDebugbarData();\n    } else if (document.readyState === 'loading') {\n        document.addEventListener('DOMContentLoaded', renderDebugbar, { once: true });\n    } else {\n        renderDebugbar();\n    }\n})();\n</script>",
	} {
		contains(t, html, expected)
	}
	if !strings.HasPrefix(html, "<script type=\"text/javascript\">\n(function () {") {
		t.Fatal(html[:80])
	}
	if !strings.HasSuffix(html, "})();\n</script>") {
		t.Fatal(html[len(html)-40:])
	}
	if n := strings.Count(html, "</script>"); n != 1 {
		t.Fatal(n)
	}
}

func TestRenderOptions(t *testing.T) {
	bar := mockBar(t)
	renderer := debugbar.NewJavascriptRenderer().
		SetVariableName("foovar").
		SetJavascriptClass("Foobar").
		SetAjaxHandlerClass("").
		SetCSPNonce("n").
		SetInitialization(true, false).
		DisableControl("mock")

	html := renderer.Render(bar, true, true)
	if !strings.HasPrefix(html, `<script type="text/javascript" nonce="n">`) {
		t.Fatal(html[:80])
	}
	contains(t, html, "const foovar = new Foobar(")
	contains(t, html, "window.foovar.addDataSet(")
	notContains(t, html, "addTab")
	notContains(t, html, "ajaxHandler")
	notContains(t, html, "setOpenHandler")

	renderer.SetInitialization(true, true)
	html = renderer.Render(bar, true, true)
	notContains(t, html, `addTab("mock"`)
	contains(t, html, `addIndicator("mock_indicator"`)

	renderer.SetAjaxHandlerClass("MyAjax").
		SetAjaxHandlerAutoShow(false).
		SetBindAjaxHandlerToFetch(false).
		SetBindAjaxHandlerToXHR(false).
		SetOpenHandlerClass("MyOpen").
		SetOpenHandlerURL("/o").
		SetSPANavigationEvents(nil)
	html = renderer.Render(bar, true, true)
	contains(t, html, "foovar.ajaxHandler = new MyAjax(foovar, undefined, false);\nfoovar.setOpenHandler(new MyOpen(")
	contains(t, html, `new Foobar({"spaNavigationEvents":[]});`)

	// AJAX rendering only adds the dataset
	html = renderer.Render(bar, false, true)
	notContains(t, html, "new Foobar")
	contains(t, html, `"(ajax)", true);`)
}

func TestDeferredAndStackedDatasets(t *testing.T) {
	first := mockBar(t)
	storage := debugbar.NewMemoryStorage(100)
	driver := debugbar.NewMemoryHTTPDriverWithSession(nil)
	first.SetStorage(storage)
	first.SetHTTPDriver(driver)
	must(t, first.StackData())

	second := mockBar(t)
	second.SetStorage(storage)
	second.SetHTTPDriver(driver)

	renderer := debugbar.NewJavascriptRenderer().SetDeferDatasets(true)
	html := renderer.Render(second, true, true)
	contains(t, html, `window.phpdebugbar.loadDataSet("`+first.CurrentRequestID()+`", "(stacked)", null, false);`)
	contains(t, html, `window.phpdebugbar.loadDataSet("`+second.CurrentRequestID()+`", "", null, true);`)
	// Rendering consumed the stack
	if second.HasStackedData() {
		t.Fatal("stack not consumed")
	}

	must(t, first.StackData())
	renderer.SetDeferDatasets(false)
	html = renderer.Render(second, true, true)
	contains(t, html, `"`+first.CurrentRequestID()+`", "(stacked)", false);`)

	// Without asking for it the stack is left alone
	must(t, first.StackData())
	notContains(t, renderer.Render(second, true, false), "(stacked)")
	if !second.HasStackedData() {
		t.Fatal("stack consumed")
	}
}

func TestInjectInHTMLResponse(t *testing.T) {
	bar := mockBar(t)
	renderer := debugbar.NewJavascriptRenderer()
	html := renderer.InjectInHTMLResponse(bar, "<html><body><p>Hi</p></BODY></html>", false)
	if !strings.HasPrefix(html, "<html><body><p>Hi</p><!-- Debugbar Widget -->\n<script") {
		t.Fatal(html[:80])
	}
	if !strings.HasSuffix(html, "</script></BODY></html>") {
		t.Fatal(html[len(html)-40:])
	}

	html = renderer.InjectInHTMLResponse(bar, "<p>fragment</p>", false)
	if !strings.HasPrefix(html, "<p>fragment</p><!-- Debugbar Widget -->") {
		t.Fatal(html[:80])
	}

	html = renderer.InjectInHTMLResponse(bar, "<body>İ</body>", true)
	if !strings.HasPrefix(html, "<body>İ<!-- Debugbar Widget -->\n<style>") || !strings.HasSuffix(html, "</script></body>") {
		t.Fatal(html[:80])
	}
}

func TestAssetHandler(t *testing.T) {
	bar := mockBar(t)
	renderer := debugbar.NewJavascriptRenderer().IgnoreCollector("mock")
	handler := debugbar.NewAssetHandler(renderer, bar)

	css, err := handler.Handle(url.Values{"type": {"css"}})
	must(t, err)
	if css.ContentType != "text/css" || len(css.Body) < 10_000 {
		t.Fatal(css.ContentType, len(css.Body))
	}
	if css.Headers[0] != (debugbar.Header{Name: "Cache-Control", Value: "public,max-age=86400"}) || css.Headers[1].Name != "ETag" {
		t.Fatal(css.Headers)
	}

	js, err := handler.Handle(url.Values{"type": {"js"}})
	must(t, err)
	if js.ContentType != "text/javascript" {
		t.Fatal(js.ContentType)
	}
	contains(t, js.Body, "PhpDebugBar")

	_, err = handler.Handle(url.Values{"type": {"png"}})
	errorIs(t, err, "Invalid type 'png'")
	_, err = handler.Handle(url.Values{})
	errorIs(t, err, "Missing type parameter in request")
}
