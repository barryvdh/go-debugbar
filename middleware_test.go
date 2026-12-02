package debugbar_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	debugbar "github.com/barryvdh/go-debugbar"
)

const document = "<html><body><h1>Hi</h1></body></html>"

func app(middleware *debugbar.Middleware) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		debugbar.FromRequest(r).Messages().Info("from the page")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Length", fmt.Sprint(len(document)))
		io.WriteString(w, document)
	})
	mux.HandleFunc("/fragment", func(w http.ResponseWriter, r *http.Request) {
		debugbar.FromRequest(r).Messages().Info("from the fragment")
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, "<p>fragment</p>")
	})
	mux.HandleFunc("/api", func(w http.ResponseWriter, r *http.Request) {
		bar, ok := debugbar.FromContext(r.Context())
		if !ok {
			http.Error(w, "no debug bar", http.StatusInternalServerError)
			return
		}
		bar.Messages().Info("from the api")
		io.WriteString(w, "ok")
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		debugbar.FromRequest(r).Messages().Info("before the redirect")
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("/teapot", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
		w.WriteHeader(http.StatusOK) // ignored, like net/http does
		io.WriteString(w, "short and stout")
	})
	mux.HandleFunc("/stream", func(w http.ResponseWriter, r *http.Request) {
		debugbar.FromRequest(r).Messages().Info("from the stream")
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: 1\n\n")
		w.(http.Flusher).Flush()
		io.WriteString(w, "data: 2\n\n")
		if err := http.NewResponseController(w).Flush(); err != nil {
			panic(err)
		}
	})
	mux.HandleFunc("/gzip", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Content-Encoding", "gzip")
		io.WriteString(w, "not really gzip </body>")
	})
	return middleware.Wrap(mux)
}

func setup() (http.Handler, *debugbar.MemoryStorage) {
	storage := debugbar.NewMemoryStorage(100)
	return app(debugbar.NewMiddleware().SetStorage(storage)), storage
}

func send(handler http.Handler, request *http.Request) (int, http.Header, string) {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Code, recorder.Header(), recorder.Body.String()
}

func get(uri string, headers ...string) *http.Request {
	request := httptest.NewRequest("GET", uri, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	return request
}

func TestInjectsIntoHTMLDocuments(t *testing.T) {
	handler, storage := setup()
	status, headers, body := send(handler, get("/?a=1&token=secretsecret", "Cookie", "session=abcdefghijkl"))
	if status != http.StatusOK {
		t.Fatal(status)
	}
	if headers.Get("phpdebugbar-id") != "" || headers.Get("Content-Length") != "" {
		t.Fatal(headers)
	}
	contains(t, body, "<h1>Hi</h1><!-- Debugbar Widget -->")
	contains(t, body, `href="/_debugbar/assets?type=css&v=`)
	contains(t, body, `setOpenHandler(new PhpDebugBar.OpenHandler({"url":"/_debugbar/open"}))`)
	contains(t, body, "from the page")
	if !strings.HasSuffix(body, "</script></body></html>") {
		t.Fatal(body[len(body)-40:])
	}

	found, err := storage.Find(nil, 1, 0)
	must(t, err)
	meta := found[0]
	eq(t, meta.Get("uri"), "/?a=1&token=secretsecret")
	eq(t, meta.Get("method"), "GET")
	eq(t, meta.Get("ip"), "192.0.2.1")
	data, err := storage.Get(str(t, meta.Get("id")))
	must(t, err)
	request := debugbar.Dig(data, "request", "data")
	eq(t, debugbar.Dig(request, "uri"), "/?a=1&token=secretsecret")
	eq(t, debugbar.Dig(request, "method"), "GET")
	eq(t, debugbar.Dig(request, "query", "a"), "1")
	eq(t, debugbar.Dig(request, "query", "token"), "se***et")
	eq(t, debugbar.Dig(request, "cookies", "session"), "abcdefghijkl")
	eq(t, debugbar.Dig(request, "headers", "cookie"), "se***kl")
	eq(t, debugbar.Dig(request, "headers", "host"), "example.com")
	if got := strings.Join(data.Keys(), ","); got != "__meta,go,messages,request,time,memory,exceptions" {
		t.Fatal(got)
	}
}

func TestOtherResponsesGetTheRequestIDHeader(t *testing.T) {
	handler, storage := setup()
	for _, uri := range []string{"/api", "/fragment", "/gzip"} {
		_, headers, body := send(handler, get(uri))
		id := headers.Get("phpdebugbar-id")
		if id == "" {
			t.Fatal(uri, headers)
		}
		notContains(t, body, "Debugbar Widget")
		data, err := storage.Get(id)
		must(t, err)
		eq(t, debugbar.Dig(data, "__meta", "uri"), uri)
	}

	// An AJAX request for a full document is not injected either
	_, headers, body := send(handler, get("/", "X-Requested-With", "XMLHttpRequest"))
	if headers.Get("phpdebugbar-id") == "" || body != document {
		t.Fatal(headers, body)
	}
	if headers.Get("Content-Length") != fmt.Sprint(len(document)) {
		t.Fatal(headers)
	}

	// The correlation id of the frontend is stored for streamed responses
	send(handler, get("/api", "phpdebugbar-request-id", "rid-1", "X-Forwarded-For", "203.0.113.9, 10.0.0.1"))
	found, err := storage.Find(map[string]string{"rid": "rid-1"}, 5, 0)
	must(t, err)
	if len(found) != 1 {
		t.Fatal(found)
	}
	eq(t, found[0].Get("ip"), "203.0.113.9")
}

func TestStatusAndBodyArePassedOn(t *testing.T) {
	handler, _ := setup()
	status, headers, body := send(handler, get("/teapot"))
	if status != http.StatusTeapot || body != "short and stout" || headers.Get("phpdebugbar-id") == "" {
		t.Fatal(status, headers, body)
	}
	status, _, body = send(handler, get("/missing"))
	if status != http.StatusNotFound || !strings.Contains(body, "404") {
		t.Fatal(status, body)
	}
	status, headers, body = send(handler, httptest.NewRequest("HEAD", "/api", nil))
	if status != http.StatusOK || headers.Get("phpdebugbar-id") == "" {
		t.Fatal(status, headers, body)
	}
}

func TestDataSurvivesRedirects(t *testing.T) {
	handler, _ := setup()
	status, headers, _ := send(handler, get("/redirect"))
	if status != http.StatusSeeOther {
		t.Fatal(status)
	}
	cookie := headers.Get("Set-Cookie")
	if !strings.HasPrefix(cookie, "debugbar_stack=") || !strings.HasSuffix(cookie, "; Path=/; Max-Age=60; HttpOnly; SameSite=Lax") {
		t.Fatal(cookie)
	}
	if headers.Get("phpdebugbar-id") != "" {
		t.Fatal(headers)
	}
	cookiePair, _, _ := strings.Cut(cookie, ";")
	_, stackedID, _ := strings.Cut(cookiePair, "=")

	_, headers, body := send(handler, get("/", "Cookie", "theme=dark; "+cookiePair))
	contains(t, body, "before the redirect")
	contains(t, body, `"`+stackedID+`", "(stacked)", false);`)
	// The cookie is cleared once the stacked data is shown
	if cookie := headers.Get("Set-Cookie"); !strings.HasPrefix(cookie, "debugbar_stack=; Path=/; Max-Age=0") {
		t.Fatal(cookie)
	}

	// For other responses the ids are passed on in a header
	_, headers, _ = send(handler, get("/api", "Cookie", cookiePair+",not/valid"))
	if headers.Get("phpdebugbar-stack") != `["`+stackedID+`"]` {
		t.Fatal(headers)
	}
	if cookie := headers.Get("Set-Cookie"); !strings.HasPrefix(cookie, "debugbar_stack=; Path=/; Max-Age=0") {
		t.Fatal(cookie)
	}
}

func TestServesAssetsAndStoredData(t *testing.T) {
	handler, _ := setup()
	status, headers, body := send(handler, get("/_debugbar/assets?type=js"))
	if status != http.StatusOK || headers.Get("Content-Type") != "text/javascript" || headers.Get("ETag") == "" {
		t.Fatal(status, headers)
	}
	contains(t, body, "PhpDebugBar")

	status, headers, body = send(handler, get("/_debugbar/assets?type=nope"))
	if status != http.StatusBadRequest || body != "Invalid type 'nope'" || headers.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatal(status, headers, body)
	}

	send(handler, get("/api"))
	_, headers, body = send(handler, get("/_debugbar/open?op=find&uri=%2Fapi"))
	if headers.Get("Content-Type") != "application/json" {
		t.Fatal(headers)
	}
	found, ok := decode(t, body).([]any)
	if !ok || len(found) != 1 {
		t.Fatal(body)
	}

	id := str(t, debugbar.Dig(found, 0, "id"))
	_, _, body = send(handler, get("/_debugbar/open?op=get&id="+id))
	eq(t, debugbar.Dig(decode(t, body), "messages", "messages", 0, "message"), "from the api")

	// Other paths under the prefix reach the application
	status, _, _ = send(handler, get("/_debugbar/other"))
	if status != http.StatusNotFound {
		t.Fatal(status)
	}
}

func TestDisabledMiddlewareDoesNothing(t *testing.T) {
	middleware := debugbar.NewMiddleware().SetEnabled(false)
	if middleware.Enabled() {
		t.Fatal("still enabled")
	}
	handler := app(middleware)
	_, headers, body := send(handler, get("/"))
	if body != document || headers.Get("phpdebugbar-id") != "" {
		t.Fatal(headers, body)
	}
	status, _, _ := send(handler, get("/_debugbar/open?op=find"))
	if status != http.StatusNotFound {
		t.Fatal(status)
	}
	// Without a debug bar in the context
	status, _, _ = send(handler, get("/api"))
	if status != http.StatusInternalServerError {
		t.Fatal(status)
	}
}

func TestWithoutStorageDataTravelsInHeaders(t *testing.T) {
	handler := app(debugbar.NewMiddleware().SetStorage(nil))
	_, headers, _ := send(handler, get("/api"))
	raw, err := url.PathUnescape(headers.Get("phpdebugbar"))
	must(t, err)
	eq(t, debugbar.Dig(decode(t, raw), "data", "messages", "messages", 0, "message"), "from the api")

	_, _, body := send(handler, get("/"))
	notContains(t, body, "setOpenHandler")
	status, _, body := send(handler, get("/_debugbar/open?op=find"))
	if status != http.StatusBadRequest || body != "DebugBar must have a storage backend to use OpenHandler" {
		t.Fatal(status, body)
	}

	// A redirect cannot stack without a storage, so its data is sent as well
	_, headers, _ = send(handler, get("/redirect"))
	if headers.Get("phpdebugbar") == "" || headers.Get("Set-Cookie") != "" {
		t.Fatal(headers)
	}
}

func TestStreamedResponsesPassThrough(t *testing.T) {
	handler, storage := setup()
	status, headers, body := send(handler, get("/stream", "phpdebugbar-request-id", "stream-1"))
	if status != http.StatusOK || body != "data: 1\n\ndata: 2\n\n" {
		t.Fatal(status, body)
	}
	if headers.Get("phpdebugbar-id") != "" {
		t.Fatal(headers)
	}
	// The data is stored once the handler is done, to be loaded by correlation id
	found, err := storage.Find(map[string]string{"rid": "stream-1"}, 5, 0)
	must(t, err)
	if len(found) != 1 {
		t.Fatal(found)
	}
	data, err := storage.Get(str(t, found[0].Get("id")))
	must(t, err)
	eq(t, debugbar.Dig(data, "messages", "messages", 0, "message"), "from the stream")
}

func TestMiddlewareSettings(t *testing.T) {
	queries := 0
	middleware := debugbar.NewMiddleware().
		SetPrefix("debug/").
		SetFactory(func() *debugbar.DebugBar {
			bar := debugbar.Standard()
			_ = bar.AddCollector(debugbar.NewQueryCollector(""))
			queries++
			return bar
		})
	middleware.Renderer().SetHideEmptyTabs(true).SetTheme("dark")
	if middleware.Prefix() != "/debug" || middleware.Storage() == nil {
		t.Fatal(middleware.Prefix())
	}
	if middleware.Renderer().OpenHandlerURL() != "/debug/open" || middleware.Renderer().AssetHandlerURL() != "/debug/assets" {
		t.Fatal("handler urls")
	}
	handler := app(middleware)
	_, _, body := send(handler, get("/"))
	contains(t, body, `{"theme":"dark","hideEmptyTabs":true,`)
	contains(t, body, "PhpDebugBar.Widgets.SQLQueriesWidget")
	contains(t, body, `href="/debug/assets?type=css&v=`)
	if queries != 1 {
		t.Fatal(queries)
	}
	status, _, body := send(handler, get("/debug/assets?type=css"))
	if status != http.StatusOK || !strings.Contains(body, "phpdebugbar") {
		t.Fatal(status)
	}
	if status, _, _ := send(handler, get("/_debugbar/assets?type=css")); status != http.StatusNotFound {
		t.Fatal(status)
	}
}

// A framework with its own request and response types drives the same
// steps without net/http handlers.
func TestScopeWithoutNetHTTPHandlers(t *testing.T) {
	storage := debugbar.NewMemoryStorage(100)
	middleware := debugbar.NewMiddleware().SetStorage(storage)

	response, ok := middleware.ServeInternal("/_debugbar/open", url.Values{"op": {"find"}})
	if !ok || response.Status != http.StatusOK || response.Body != "[]" {
		t.Fatal(response, ok)
	}
	if _, ok := middleware.ServeInternal("/other", nil); ok {
		t.Fatal("not an internal route")
	}

	scope := middleware.Begin(debugbar.RequestInfo{
		Method:     "POST",
		Path:       "/submit",
		RawQuery:   "x=1",
		Header:     http.Header{"Accept": {"text/html"}},
		RemoteAddr: "198.51.100.7",
	})
	scope.Bar().Messages().Info("handled")
	header := http.Header{"Content-Type": {"text/html"}}
	body := scope.End(http.StatusOK, header, []byte("<body>done</body>"))
	contains(t, string(body), "<body>done<!-- Debugbar Widget -->")
	contains(t, string(body), "handled")

	found, err := storage.Find(nil, 1, 0)
	must(t, err)
	eq(t, found[0].Get("uri"), "/submit?x=1")
	eq(t, found[0].Get("method"), "POST")
	eq(t, found[0].Get("ip"), "198.51.100.7")

	scope = middleware.Begin(debugbar.RequestInfo{Method: "GET", Path: "/json", Header: http.Header{}})
	header = http.Header{"Content-Type": {"application/json"}}
	body = scope.End(http.StatusOK, header, []byte("{}"))
	if string(body) != "{}" || header.Get("phpdebugbar-id") != scope.Bar().CurrentRequestID() {
		t.Fatal(header)
	}
}
