package debugbar

import (
	"bufio"
	"bytes"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// StackCookie is the name of the cookie that carries the ids of the
// datasets stacked by redirects.
const StackCookie = "debugbar_stack"

// CorrelationHeader is the request header in which the frontend sends the
// correlation id of an AJAX request.
const CorrelationHeader = "phpdebugbar-request-id"

// Middleware adds the debug bar to a net/http application.
//
// For every request it creates a [DebugBar], which handlers get with
// [FromContext]. It injects the bar into HTML documents, sends the request
// id in the headers of other responses, keeps data across redirects and
// serves the assets and stored datasets under its prefix.
//
//	bar := debugbar.NewMiddleware().SetEnabled(os.Getenv("APP_DEBUG") == "true")
//	http.ListenAndServe(":8000", bar.Wrap(mux))
//
// Responses are buffered until the handler returns, because the data is
// only complete then. A handler that flushes its response (streaming)
// switches to passing writes through: such a response gets no bar and no
// headers, but its data is still collected and stored.
//
// A Middleware is safe for concurrent use. Frameworks that do not use
// net/http handlers can drive it through [Middleware.ServeInternal],
// [Middleware.Begin] and [Scope.End].
type Middleware struct {
	renderer *JavascriptRenderer

	mu      sync.RWMutex
	enabled bool
	prefix  string
	storage Storage
	factory func() *DebugBar
}

// NewMiddleware creates an enabled middleware with a standard debug bar,
// keeping the last 100 requests in memory and serving its routes under
// "/_debugbar".
func NewMiddleware() *Middleware {
	m := &Middleware{
		renderer: NewJavascriptRenderer(),
		enabled:  true,
		prefix:   "/_debugbar",
		storage:  NewMemoryStorage(100),
		factory:  Standard,
	}
	m.updateURLs()
	return m
}

// updateURLs must be called with the lock held or before the middleware is
// shared.
func (m *Middleware) updateURLs() {
	m.renderer.SetAssetHandlerURL(m.prefix + "/assets")
	if m.storage != nil {
		m.renderer.SetOpenHandlerURL(m.prefix + "/open")
	} else {
		m.renderer.SetOpenHandlerURL("")
	}
}

// SetEnabled turns the debug bar on or off. When off, the middleware does
// nothing.
func (m *Middleware) SetEnabled(enabled bool) *Middleware {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.enabled = enabled
	return m
}

// Enabled reports whether the debug bar is on.
func (m *Middleware) Enabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.enabled
}

// SetPrefix sets the path prefix of the debug bar's own routes. The default
// is "/_debugbar".
func (m *Middleware) SetPrefix(prefix string) *Middleware {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.prefix = "/" + strings.Trim(prefix, "/")
	m.updateURLs()
	return m
}

// Prefix returns the path prefix of the debug bar's own routes.
func (m *Middleware) Prefix() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.prefix
}

// SetStorage sets where collected data is stored. Without a storage (nil),
// data is sent in the response headers and previous requests cannot be
// opened.
func (m *Middleware) SetStorage(storage Storage) *Middleware {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.storage = storage
	m.updateURLs()
	return m
}

// Storage returns the storage, or nil.
func (m *Middleware) Storage() Storage {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.storage
}

// SetFactory sets the function that creates the debug bar for each request.
// Use it to add your own collectors. The default is [Standard].
func (m *Middleware) SetFactory(factory func() *DebugBar) *Middleware {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.factory = factory
	return m
}

// Renderer returns the renderer, to change settings such as the theme. The
// URLs of the open and asset handlers are managed by the middleware.
func (m *Middleware) Renderer() *JavascriptRenderer {
	return m.renderer
}

// NewDebugBar creates a debug bar with the factory and gives it the storage.
func (m *Middleware) NewDebugBar() *DebugBar {
	m.mu.RLock()
	factory, storage := m.factory, m.storage
	m.mu.RUnlock()
	bar := factory()
	bar.SetStorage(storage)
	return bar
}

// ServeInternal handles the debug bar's own routes: "<prefix>/open" and
// "<prefix>/assets". path is the request path and query its decoded query
// parameters. The second result is false when the path is not one of the
// routes.
func (m *Middleware) ServeInternal(path string, query url.Values) (*HandlerResponse, bool) {
	route, ok := strings.CutPrefix(path, m.Prefix())
	if !ok {
		return nil, false
	}
	var response *HandlerResponse
	var err error
	switch route {
	case "/open":
		if storage := m.Storage(); storage != nil {
			response, err = NewOpenHandlerWithStorage(storage).Handle(query)
		} else {
			err = errNoStorage
		}
	case "/assets":
		response, err = NewAssetHandler(m.renderer, m.NewDebugBar()).Handle(query)
	default:
		return nil, false
	}
	if err != nil {
		response = errorResponse(err)
	}
	return response, true
}

// RequestInfo describes an incoming request to [Middleware.Begin].
type RequestInfo struct {
	Method string
	// Path is the request path as sent by the client, without the query.
	Path string
	// RawQuery is the encoded query string, without the "?".
	RawQuery string
	Header   http.Header
	// RemoteAddr is the address of the client, with or without a port. An
	// X-Forwarded-For header takes precedence.
	RemoteAddr string
}

// RequestInfoFromHTTP describes a net/http request.
func RequestInfoFromHTTP(r *http.Request) RequestInfo {
	header := r.Header
	if r.Host != "" && header.Get("Host") == "" {
		header = header.Clone()
		header.Set("Host", r.Host)
	}
	return RequestInfo{
		Method:     r.Method,
		Path:       r.URL.EscapedPath(),
		RawQuery:   r.URL.RawQuery,
		Header:     header,
		RemoteAddr: r.RemoteAddr,
	}
}

// Scope is the debug bar of one request, between [Middleware.Begin] and
// [Scope.End].
type Scope struct {
	middleware *Middleware
	bar        *DebugBar
	driver     *MemoryHTTPDriver
	namespace  string
	isAjax     bool
	hadStack   bool
}

// Bar returns the debug bar of the request.
func (s *Scope) Bar() *DebugBar {
	return s.bar
}

func parseCookies(header http.Header) Object {
	cookies := Object{}
	for _, line := range header.Values("Cookie") {
		for _, pair := range strings.Split(line, ";") {
			if name, value, ok := strings.Cut(strings.TrimSpace(pair), "="); ok {
				cookies.Set(name, urlDecode(value))
			}
		}
	}
	return cookies
}

func isStackID(id string) bool {
	for _, c := range id {
		if !isIdentChar(c) || c == '_' {
			return false
		}
	}
	return id != ""
}

func clientIP(info RequestInfo) string {
	if forwarded := info.Header.Get("X-Forwarded-For"); forwarded != "" {
		first, _, _ := strings.Cut(forwarded, ",")
		return strings.TrimSpace(first)
	}
	if host, _, err := net.SplitHostPort(info.RemoteAddr); err == nil {
		return host
	}
	return info.RemoteAddr
}

// Begin creates the debug bar for a request and fills it with the request
// data. Call [Scope.End] (or [Scope.EndStreamed]) when the response is ready.
func (m *Middleware) Begin(info RequestInfo) *Scope {
	bar := m.NewDebugBar()
	uri := info.Path
	if info.RawQuery != "" {
		uri += "?" + info.RawQuery
	}
	bar.SetRequest(info.Method, uri, clientIP(info))
	rid := info.Header.Get(CorrelationHeader)
	if rid != "" {
		bar.SetCorrelationID(rid)
	}

	// Data stacked by previous redirects travels in a cookie holding the request ids
	cookies := parseCookies(info.Header)
	stacked := Object{}
	if value, ok := cookies.Get(StackCookie).(string); ok {
		for _, id := range strings.Split(value, ",") {
			if isStackID(id) && len(stacked) < 10 {
				stacked.Set(id, nil)
			}
		}
	}
	cookies.Delete(StackCookie)

	scope := &Scope{
		middleware: m,
		bar:        bar,
		namespace:  bar.StackDataSessionNamespace(),
		isAjax:     strings.EqualFold(info.Header.Get("X-Requested-With"), "XMLHttpRequest") || rid != "",
		hadStack:   len(stacked) > 0,
	}
	session := map[string]any{}
	if scope.hadStack {
		session[scope.namespace] = stacked
	}
	scope.driver = NewMemoryHTTPDriverWithSession(session)
	bar.SetHTTPDriver(scope.driver)

	if collector, ok := First[*RequestDataCollector](bar); ok {
		headers := Object{}
		names := make([]string, 0, len(info.Header))
		for name := range info.Header {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			headers.Set(strings.ToLower(name), strings.Join(info.Header[name], ", "))
		}
		collector.Set("uri", uri)
		collector.Set("method", info.Method)
		collector.Set("query", parseQuery(info.RawQuery))
		collector.Set("headers", headers)
		collector.Set("cookies", cookies)
	}
	if timeline := bar.Time(); timeline != nil {
		timeline.SetRequestStartTime(time.Time{})
	}
	if memory, ok := First[*MemoryCollector](bar); ok {
		memory.ResetMemoryBaseline()
	}
	return scope
}

func stackCookie(value string, maxAge string) string {
	return StackCookie + "=" + value + "; Path=/; Max-Age=" + maxAge + "; HttpOnly; SameSite=Lax"
}

func setHeaders(target http.Header, headers []Header) {
	for _, h := range headers {
		target.Set(h.Name, h.Value)
	}
}

// clearStackCookie expires the cookie once the stacked data was consumed.
func (s *Scope) clearStackCookie(header http.Header) {
	if s.hadStack && !s.driver.HasSessionValue(s.namespace) {
		header.Add("Set-Cookie", stackCookie("", "0"))
	}
}

// End finishes the request. Given the status, headers and complete body of
// the response it returns the body to send, and changes header in place:
//
//   - a redirect stacks the data, so the next page shows it;
//   - a full HTML document (one that contains "</body>" and was not
//     requested with AJAX) gets the bar injected;
//   - any other response gets the "phpdebugbar-id" header, or the data in
//     "phpdebugbar" headers when there is no storage.
func (s *Scope) End(status int, header http.Header, body []byte) []byte {
	contentType := strings.ToLower(header.Get("Content-Type"))
	isRedirect := status >= 300 && status < 400 && header.Get("Location") != ""

	if isRedirect && s.bar.IsDataPersisted() {
		// Keep the data for the page the browser is redirected to
		if err := s.bar.StackData(); err == nil {
			ids := strings.Join(s.bar.StackedIDs(false), ",")
			header.Add("Set-Cookie", stackCookie(rawURLEncode(ids), "60"))
		}
		return body
	}

	encoding := strings.ToLower(header.Get("Content-Encoding"))
	isDocument := strings.HasPrefix(contentType, "text/html") && !s.isAjax &&
		(encoding == "" || encoding == "identity") &&
		bytes.Contains(bytes.ToLower(body), []byte("</body>"))
	// Only full documents get the bar; everything else is reported through headers
	if isDocument {
		injected := s.middleware.renderer.InjectInHTMLResponse(s.bar, string(body), true)
		header.Del("Content-Length")
		s.clearStackCookie(header)
		return []byte(injected)
	}

	dataHeaders := s.bar.Headers(true, DefaultHeaderName, 4096)
	s.clearStackCookie(header)
	setHeaders(header, dataHeaders)
	return body
}

// EndStreamed finishes a request whose response was already sent, such as
// a streamed one. The data is collected and stored, so the frontend can
// still load it by its correlation id.
func (s *Scope) EndStreamed() {
	s.bar.Data()
}

// Wrap returns a handler that adds the debug bar to next.
func (m *Middleware) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !m.Enabled() {
			next.ServeHTTP(w, r)
			return
		}
		if response, ok := m.ServeInternal(r.URL.Path, r.URL.Query()); ok {
			response.WriteTo(w)
			return
		}

		scope := m.Begin(RequestInfoFromHTTP(r))
		recorder := &responseRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r.WithContext(NewContext(r.Context(), scope.bar)))

		if recorder.passthrough {
			scope.EndStreamed()
			return
		}
		body := scope.End(recorder.status, w.Header(), recorder.body.Bytes())
		w.WriteHeader(recorder.status)
		if len(body) > 0 {
			_, _ = w.Write(body)
		}
	})
}

// FromRequest returns the debug bar of a request handled through
// [Middleware.Wrap]. When the middleware is disabled or missing it returns a
// detached standard debug bar, so handlers work the same in production;
// what they record is simply dropped.
func FromRequest(r *http.Request) *DebugBar {
	if bar, ok := FromContext(r.Context()); ok {
		return bar
	}
	return Standard()
}

// responseRecorder buffers a response until the handler returns. Flushing
// or hijacking switches to passing everything through.
type responseRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	passthrough bool
	body        bytes.Buffer
}

func (w *responseRecorder) WriteHeader(status int) {
	if w.passthrough {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		// Informational responses are sent right away and do not end the response
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if !w.wroteHeader {
		w.status, w.wroteHeader = status, true
	}
}

func (w *responseRecorder) Write(p []byte) (int, error) {
	if w.passthrough {
		return w.ResponseWriter.Write(p)
	}
	w.wroteHeader = true
	return w.body.Write(p)
}

// startPassthrough sends what was buffered so far.
func (w *responseRecorder) startPassthrough() error {
	if w.passthrough {
		return nil
	}
	w.passthrough = true
	w.ResponseWriter.WriteHeader(w.status)
	_, err := w.ResponseWriter.Write(w.body.Bytes())
	w.body.Reset()
	return err
}

// Flush implements [http.Flusher].
func (w *responseRecorder) Flush() {
	_ = w.FlushError()
}

// FlushError is used by [http.ResponseController].
func (w *responseRecorder) FlushError() error {
	if err := w.startPassthrough(); err != nil {
		return err
	}
	return http.NewResponseController(w.ResponseWriter).Flush()
}

// Hijack implements [http.Hijacker].
func (w *responseRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, rw, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.passthrough = true
	}
	return conn, rw, err
}

// Unwrap gives [http.ResponseController] access to the wrapped writer.
func (w *responseRecorder) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
