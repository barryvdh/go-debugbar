// Package debugbar displays a debug bar in the browser with information
// from a Go web application.
//
// It is a port of php-debugbar: data collectors gather information during a
// request, and the JavaScript frontend shows it in a bar at the bottom of
// the page.
//
//	bar := debugbar.Standard()
//	bar.Messages().Info("hello world!")
//
//	renderer := debugbar.NewJavascriptRenderer()
//	html := "<html><head>" + renderer.RenderHead(bar) + "</head><body>" +
//		renderer.Render(bar, true, true) + "</body></html>"
//
// For net/http applications [Middleware] does all of this per request.
//
// The debug bar exposes application internals. Only enable it in development.
package debugbar

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

// DefaultHeaderName is the name of the response header that carries the
// data; "-id" and "-stack" are appended for the id-only variants.
const DefaultHeaderName = "phpdebugbar"

// Dataset is collected data together with the id of its request.
type Dataset struct {
	ID   string
	Data Object
}

// DebugBar is the main debug bar object. It manages data collectors and
// describes a single request.
//
// All methods are safe for concurrent use, so a debug bar can be shared with
// everything that takes part in the request.
//
//	bar := debugbar.New()
//	messages := debugbar.NewMessagesCollector("")
//	bar.AddCollector(messages)
//	messages.Info("foobar")
type DebugBar struct {
	mu                       sync.Mutex
	collectors               []DataCollector
	data                     Object
	collected                bool
	requestID                string
	idGenerator              RequestIDGenerator
	storage                  Storage
	httpDriver               HTTPDriver
	stackNamespace           string
	stackAlwaysUseSession    bool
	useOpenHandlerForHeaders bool
	formatter                *DataFormatter
	editorTemplate           string
	replacements             []PathMapping
	hasReplacements          bool
	hasRequest               bool
	method                   string
	uri                      string
	ip                       string
	rid                      string
}

// New creates a debug bar without collectors.
func New() *DebugBar {
	return &DebugBar{
		idGenerator:    DefaultRequestIDGenerator{},
		httpDriver:     NewMemoryHTTPDriver(),
		stackNamespace: "PHPDEBUGBAR_STACK_DATA",
	}
}

// Standard creates a debug bar with the standard collectors: Go info,
// messages, request data, time, memory and exceptions.
func Standard() *DebugBar {
	bar := New()
	for _, collector := range []DataCollector{
		NewGoInfoCollector(),
		NewMessagesCollector(""),
		NewRequestDataCollector(),
		NewTimeDataCollector(),
		NewMemoryCollector(),
		NewExceptionsCollector("", ""),
	} {
		_ = bar.AddCollector(collector)
	}
	return bar
}

// AddCollector adds a data collector. It fails when the name is reserved or
// already in use.
func (d *DebugBar) AddCollector(collector DataCollector) error {
	name := collector.Name()
	if name == "__meta" {
		return errors.New("'__meta' is a reserved name and cannot be used as a collector name")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, existing := range d.collectors {
		if existing.Name() == name {
			return fmt.Errorf("'%s' is already a registered collector", name)
		}
	}
	if configurable, ok := collector.(Configurable); ok {
		base := configurable.Base()
		if d.formatter != nil {
			base.SetFormatter(*d.formatter)
		}
		template, replacements, hasReplacements := d.editorTemplate, d.replacements, d.hasReplacements
		base.ConfigureEditorLinks(func(links *EditorLinks) {
			if template != "" {
				links.SetTemplate(template, false)
			}
			if hasReplacements {
				links.SetReplacements(replacements)
			}
		})
	}
	d.collectors = append(d.collectors, collector)
	return nil
}

// HasCollector reports whether a data collector with the given name was added.
func (d *DebugBar) HasCollector(name string) bool {
	_, err := d.Collector(name)
	return err == nil
}

// Collector returns a data collector by name.
func (d *DebugBar) Collector(name string) (DataCollector, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, collector := range d.collectors {
		if collector.Name() == name {
			return collector, nil
		}
	}
	return nil, fmt.Errorf("'%s' is not a registered collector", name)
}

// Get returns the data collector with the given name as its concrete type.
// The second result is false when it is missing or of another type.
//
//	queries, ok := debugbar.Get[*debugbar.QueryCollector](bar, "queries")
func Get[C DataCollector](d *DebugBar, name string) (C, bool) {
	collector, err := d.Collector(name)
	if err != nil {
		var zero C
		return zero, false
	}
	typed, ok := collector.(C)
	return typed, ok
}

// First returns the first data collector of the given type.
//
//	queries, ok := debugbar.First[*debugbar.QueryCollector](bar)
func First[C DataCollector](d *DebugBar) (C, bool) {
	for _, collector := range d.Collectors() {
		if typed, ok := collector.(C); ok {
			return typed, true
		}
	}
	var zero C
	return zero, false
}

// Messages returns the first messages collector, or nil when none was added.
func (d *DebugBar) Messages() *MessagesCollector {
	collector, _ := First[*MessagesCollector](d)
	return collector
}

// Time returns the time collector, or nil when none was added.
func (d *DebugBar) Time() *TimeDataCollector {
	collector, _ := First[*TimeDataCollector](d)
	return collector
}

// Exceptions returns the first exceptions collector, or nil when none was
// added.
func (d *DebugBar) Exceptions() *ExceptionsCollector {
	collector, _ := First[*ExceptionsCollector](d)
	return collector
}

// RemoveCollector removes a data collector.
func (d *DebugBar) RemoveCollector(name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, collector := range d.collectors {
		if collector.Name() == name {
			d.collectors = append(d.collectors[:i:i], d.collectors[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("'%s' is not a registered collector", name)
}

// Collectors returns all data collectors, in the order they were added.
func (d *DebugBar) Collectors() []DataCollector {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]DataCollector(nil), d.collectors...)
}

func (d *DebugBar) bases() []*CollectorBase {
	var bases []*CollectorBase
	for _, collector := range d.Collectors() {
		if configurable, ok := collector.(Configurable); ok {
			bases = append(bases, configurable.Base())
		}
	}
	return bases
}

// LinkTimeCollector shows what the other collectors record on the timeline.
// Call it after adding the collectors.
func (d *DebugBar) LinkTimeCollector() {
	timeline := d.Time()
	if timeline == nil {
		return
	}
	for _, base := range d.bases() {
		if base != &timeline.CollectorBase {
			base.SetTimeCollector(timeline)
		}
	}
}

// SetDataFormatter sets the formatter used by all current and future
// collectors.
func (d *DebugBar) SetDataFormatter(formatter DataFormatter) {
	d.mu.Lock()
	d.formatter = &formatter
	d.mu.Unlock()
	for _, base := range d.bases() {
		base.SetFormatter(formatter)
	}
}

// SetRequestIDGenerator sets the request id generator.
func (d *DebugBar) SetRequestIDGenerator(generator RequestIDGenerator) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.idGenerator = generator
}

// CurrentRequestID returns the id of the current request.
func (d *DebugBar) CurrentRequestID() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.requestID == "" {
		d.requestID = d.idGenerator.Generate()
	}
	return d.requestID
}

// SetStorage sets the storage backend used to persist the collected data.
// Pass nil to remove it.
func (d *DebugBar) SetStorage(storage Storage) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.storage = storage
}

// Storage returns the storage backend, or nil.
func (d *DebugBar) Storage() Storage {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.storage
}

// IsDataPersisted reports whether the data will be persisted.
func (d *DebugBar) IsDataPersisted() bool {
	return d.Storage() != nil
}

// SetHTTPDriver sets the HTTP driver.
func (d *DebugBar) SetHTTPDriver(driver HTTPDriver) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.httpDriver = driver
}

// HTTPDriver returns the HTTP driver.
func (d *DebugBar) HTTPDriver() HTTPDriver {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.httpDriver
}

// SetRequest describes the request being handled, for the metadata of the
// dataset. Without it the dataset is attributed to the command line. The ip
// may be empty.
func (d *DebugBar) SetRequest(method, uri, ip string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.hasRequest = true
	d.method, d.uri, d.ip = method, uri, ip
}

// SetCorrelationID sets the correlation id the frontend sent in the
// "phpdebugbar-request-id" header. It is sanitized and limited to 64
// characters.
func (d *DebugBar) SetCorrelationID(rid string) {
	var b strings.Builder
	for _, c := range rid {
		if b.Len() == 64 {
			break
		}
		if c == '-' || c == '_' || c == '.' || isIdentChar(c) {
			b.WriteRune(c)
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rid = b.String()
}

// SetUseOpenHandlerForHeaders sends only the request id in the headers when
// a storage is set, so the frontend loads the data through the open handler.
func (d *DebugBar) SetUseOpenHandlerForHeaders(enabled bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.useOpenHandlerForHeaders = enabled
}

// SetEditor sets the editor used for links to source files, e.g. "vscode".
// See [EditorTemplates] for the known names; unknown names are ignored.
func (d *DebugBar) SetEditor(editor string) {
	if template, ok := EditorTemplates[editor]; ok {
		d.setEditorTemplate(template)
	}
}

// SetEditorTemplate sets a custom editor link template; %f is the file and
// %l the line, e.g. "vscode://file/%f:%l". With useAjax the link is opened
// in the background instead of navigating to it.
func (d *DebugBar) SetEditorTemplate(template string, useAjax bool) {
	if useAjax {
		template = "javascript:(()=>{let r=new XMLHttpRequest;r.open('get','" + template + "');r.send();})()"
	}
	d.setEditorTemplate(template)
}

func (d *DebugBar) setEditorTemplate(template string) {
	d.mu.Lock()
	d.editorTemplate = template
	d.mu.Unlock()
	for _, base := range d.bases() {
		base.ConfigureEditorLinks(func(links *EditorLinks) {
			links.SetTemplate(template, false)
		})
	}
}

// SetRemoteReplacements maps server paths to local paths in editor links,
// e.g. /var/www/remote/ to /home/local/.
func (d *DebugBar) SetRemoteReplacements(replacements []PathMapping) {
	replacements = append([]PathMapping(nil), replacements...)
	d.mu.Lock()
	d.replacements, d.hasReplacements = replacements, true
	d.mu.Unlock()
	for _, base := range d.bases() {
		base.ConfigureEditorLinks(func(links *EditorLinks) {
			links.SetReplacements(replacements)
		})
	}
}

// CollectMetaData collects metadata about the current request.
func (d *DebugBar) CollectMetaData() Object {
	id := d.CurrentRequestID()
	now := time.Now()
	d.mu.Lock()
	defer d.mu.Unlock()
	meta := Object{
		{Key: "id", Value: id},
		{Key: "datetime", Value: formatDatetime(now)},
		{Key: "utime", Value: unixSeconds(now)},
	}
	if d.rid != "" {
		meta.Set("rid", d.rid)
	}
	if d.hasRequest {
		meta.Set("method", d.method)
		meta.Set("uri", d.uri)
		meta.Set("ip", nullable(d.ip))
	} else {
		exe, _ := os.Executable()
		meta.Set("method", "CLI")
		meta.Set("uri", nullable(exe))
		meta.Set("ip", "127.0.0.1")
	}
	return meta
}

// Collect collects the data from the collectors and saves it to the
// storage, if any. The result must be treated as read-only.
func (d *DebugBar) Collect() Object {
	meta := d.CollectMetaData()
	collectors := d.Collectors()

	// Late collectors (the timeline) run last to catch items added during
	// collection, but the data keeps the order in which collectors were added.
	collected := make([]any, len(collectors))
	for _, late := range []bool{false, true} {
		for i, collector := range collectors {
			lateCollector, ok := collector.(LateCollector)
			if (ok && lateCollector.CollectsLate()) == late {
				collected[i] = ToValue(collector.Collect())
			}
		}
	}
	data := make(Object, 0, len(collectors)+1)
	data = append(data, Member{Key: "__meta", Value: meta})
	for i, collector := range collectors {
		data = append(data, Member{Key: collector.Name(), Value: collected[i]})
	}

	id := d.CurrentRequestID()
	d.mu.Lock()
	d.data, d.collected = data, true
	storage := d.storage
	d.mu.Unlock()
	if storage != nil {
		// A failing storage must never break the request being debugged
		_ = storage.Save(id, data)
	}
	return data
}

// Data returns the collected data, collecting it if that has not happened
// yet. The result must be treated as read-only.
func (d *DebugBar) Data() Object {
	d.mu.Lock()
	data, collected := d.data, d.collected
	d.mu.Unlock()
	if collected {
		return data
	}
	return d.Collect()
}

// HasCollected reports whether data has been collected for the current
// request.
func (d *DebugBar) HasCollected() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.collected
}

// Reset clears the collected data and resets all collectors for a new
// request.
func (d *DebugBar) Reset() {
	d.mu.Lock()
	d.requestID = ""
	d.data, d.collected = nil, false
	d.rid = ""
	d.mu.Unlock()
	for _, collector := range d.Collectors() {
		if resettable, ok := collector.(Resettable); ok {
			resettable.Reset()
		}
	}
}

// DataAsHeaders returns HTTP headers containing the data, split in chunks
// of at most maxHeaderLength bytes. When the data is larger than
// maxTotalHeaderLength an error message is sent instead.
func (d *DebugBar) DataAsHeaders(headerName string, maxHeaderLength, maxTotalHeaderLength int) []Header {
	data := rawURLEncode(encodeString(Object{
		{Key: "id", Value: d.CurrentRequestID()},
		{Key: "data", Value: d.Data()},
	}))
	if len(data) > maxTotalHeaderLength {
		data = rawURLEncode(`{"error":"Maximum header size exceeded"}`)
	}
	// The encoded data is ASCII, so it can be split at any byte
	maxHeaderLength = max(maxHeaderLength, 1)
	var headers []Header
	for i := 0; len(data) > 0; i++ {
		chunk := data[:min(maxHeaderLength, len(data))]
		data = data[len(chunk):]
		name := headerName
		if i > 0 {
			name = fmt.Sprintf("%s-%d", headerName, i)
		}
		headers = append(headers, Header{Name: name, Value: chunk})
	}
	return headers
}

// Headers returns the headers to add to an AJAX response: the request id
// when useOpenHandler is set and the debug bar has a storage, otherwise the
// data itself. See [DebugBar.ResponseHeaders] for the configured default.
func (d *DebugBar) Headers(useOpenHandler bool, headerName string, maxHeaderLength int) []Header {
	d.mu.Lock()
	stackInSession := d.stackAlwaysUseSession
	d.mu.Unlock()
	if !useOpenHandler || !d.IsDataPersisted() {
		return d.DataAsHeaders(headerName, maxHeaderLength, 250_000)
	}
	d.Data()
	headers := []Header{{Name: headerName + "-id", Value: d.CurrentRequestID()}}
	// Stacked data can only be loaded by id when it is in the storage
	if !stackInSession && d.HasStackedData() {
		if ids := d.StackedIDs(true); len(ids) > 0 {
			headers = append(headers, Header{Name: headerName + "-stack", Value: encodeString(ids)})
		}
	}
	return headers
}

// ResponseHeaders returns the headers to add to an AJAX response, using the
// default header name and the setting of
// [DebugBar.SetUseOpenHandlerForHeaders].
func (d *DebugBar) ResponseHeaders() []Header {
	d.mu.Lock()
	useOpenHandler := d.useOpenHandlerForHeaders
	d.mu.Unlock()
	return d.Headers(useOpenHandler, DefaultHeaderName, 4096)
}

// SendDataInHeaders sends the data through the HTTP headers, using the HTTP
// driver; see [DebugBar.ResponseHeaders].
func (d *DebugBar) SendDataInHeaders() {
	d.HTTPDriver().SetHeaders(d.ResponseHeaders())
}

// SendDataInHeadersWith is like [DebugBar.SendDataInHeaders] with an
// explicit choice between sending the request id and the data.
func (d *DebugBar) SendDataInHeadersWith(useOpenHandler bool) {
	d.HTTPDriver().SetHeaders(d.Headers(useOpenHandler, DefaultHeaderName, 4096))
}

func (d *DebugBar) stackSession() (HTTPDriver, string, error) {
	d.mu.Lock()
	driver, namespace := d.httpDriver, d.stackNamespace
	d.mu.Unlock()
	if !driver.IsSessionStarted() {
		return nil, "", errors.New("Session must be started before using stack data in the debug bar")
	}
	if !driver.HasSessionValue(namespace) {
		driver.SetSessionValue(namespace, Object{})
	}
	return driver, namespace, nil
}

func (d *DebugBar) stackInSession() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.storage == nil || d.stackAlwaysUseSession
}

// StackData stacks the data in the session for later rendering, e.g. before
// a redirect. With a storage only the request id is kept in the session.
func (d *DebugBar) StackData() error {
	driver, namespace, err := d.stackSession()
	if err != nil {
		return err
	}
	var data any
	if d.stackInSession() {
		data = d.Data()
	} else if !d.HasCollected() {
		d.Collect()
	}
	value, _ := driver.SessionValue(namespace)
	stack := append(Object(nil), toObject(value)...)
	stack.Set(d.CurrentRequestID(), data)
	driver.SetSessionValue(namespace, stack)
	return nil
}

func (d *DebugBar) stackedValue(remove bool) (Object, error) {
	driver, namespace, err := d.stackSession()
	if err != nil {
		return nil, err
	}
	value, _ := driver.SessionValue(namespace)
	if remove {
		driver.DeleteSessionValue(namespace)
	}
	return toObject(value), nil
}

// HasStackedData reports whether there is stacked data in the session.
func (d *DebugBar) HasStackedData() bool {
	stack, err := d.stackedValue(false)
	return err == nil && len(stack) > 0
}

// StackedData returns the data stacked in the session, optionally removing
// it from the session.
func (d *DebugBar) StackedData(remove bool) []Dataset {
	stack, err := d.stackedValue(remove)
	if err != nil {
		return nil
	}
	storage := d.Storage()
	if d.stackInSession() {
		storage = nil
	}
	var datasets []Dataset
	for _, m := range stack {
		data, _ := m.Value.(Object)
		if storage != nil {
			data, _ = storage.Get(m.Key)
		}
		if len(data) > 0 {
			datasets = append(datasets, Dataset{ID: m.Key, Data: data})
		}
	}
	return datasets
}

// StackedIDs returns the ids of the data stacked in the session, optionally
// removing them from the session.
func (d *DebugBar) StackedIDs(remove bool) []string {
	stack, err := d.stackedValue(remove)
	if err != nil {
		return nil
	}
	return stack.Keys()
}

// SetStackDataSessionNamespace sets the key used in the session for stacked
// data.
func (d *DebugBar) SetStackDataSessionNamespace(namespace string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stackNamespace = namespace
}

// StackDataSessionNamespace returns the key used in the session for stacked
// data.
func (d *DebugBar) StackDataSessionNamespace() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stackNamespace
}

// SetStackAlwaysUseSessionStorage keeps stacked data in the session even if
// a storage is set.
func (d *DebugBar) SetStackAlwaysUseSessionStorage(enabled bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stackAlwaysUseSession = enabled
}

// IsStackAlwaysUseSessionStorage reports whether stacked data is kept in the
// session even if a storage is set.
func (d *DebugBar) IsStackAlwaysUseSessionStorage() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.stackAlwaysUseSession
}
