package debugbar_test

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"testing"

	debugbar "github.com/barryvdh/go-debugbar"
)

func withSession(bar *debugbar.DebugBar) *debugbar.MemoryHTTPDriver {
	driver := debugbar.NewMemoryHTTPDriverWithSession(nil)
	bar.SetHTTPDriver(driver)
	return driver
}

func TestAddCollector(t *testing.T) {
	bar := debugbar.New()
	must(t, bar.AddCollector(mock()))
	if !bar.HasCollector("mock") {
		t.Fatal("missing collector")
	}
	collector, err := bar.Collector("mock")
	must(t, err)
	if collector.Name() != "mock" || len(bar.Collectors()) != 1 {
		t.Fatal("collectors")
	}
}

func TestAddCollectorWithSameNameFails(t *testing.T) {
	bar := debugbar.New()
	must(t, bar.AddCollector(mock()))
	errorIs(t, bar.AddCollector(mock()), "'mock' is already a registered collector")
}

func TestReservedAndMissingCollectors(t *testing.T) {
	bar := debugbar.New()
	errorIs(t, bar.AddCollector(mockCollector{"__meta", nil}), "'__meta' is a reserved name and cannot be used as a collector name")
	_, err := bar.Collector("nope")
	errorIs(t, err, "'nope' is not a registered collector")
	errorIs(t, bar.RemoveCollector("nope"), "'nope' is not a registered collector")
	must(t, bar.AddCollector(mock()))
	must(t, bar.RemoveCollector("mock"))
	if bar.HasCollector("mock") {
		t.Fatal("not removed")
	}
}

func TestTypedAccess(t *testing.T) {
	bar := debugbar.Standard()
	if _, ok := debugbar.Get[*debugbar.MessagesCollector](bar, "messages"); !ok {
		t.Fatal("messages by name")
	}
	if _, ok := debugbar.Get[*debugbar.TimeDataCollector](bar, "messages"); ok {
		t.Fatal("wrong type")
	}
	if _, ok := debugbar.Get[*debugbar.TimeDataCollector](bar, "nope"); ok {
		t.Fatal("missing name")
	}
	if request, ok := debugbar.First[*debugbar.RequestDataCollector](bar); !ok || request.Name() != "request" {
		t.Fatal("request by type")
	}
	if _, ok := debugbar.First[*debugbar.QueryCollector](bar); ok {
		t.Fatal("no query collector was added")
	}
	if bar.Messages() == nil || bar.Time() == nil || bar.Exceptions() == nil {
		t.Fatal("convenience getters")
	}
	empty := debugbar.New()
	if empty.Messages() != nil || empty.Time() != nil || empty.Exceptions() != nil {
		t.Fatal("expected nil without collectors")
	}
	var names []string
	for _, c := range bar.Collectors() {
		names = append(names, c.Name())
	}
	if got := strings.Join(names, ","); got != "go,messages,request,time,memory,exceptions" {
		t.Fatal(got)
	}
}

func TestCollectAndStorage(t *testing.T) {
	bar := debugbar.New()
	storage := debugbar.NewMemoryStorage(100)
	bar.SetStorage(storage)
	must(t, bar.AddCollector(mock()))
	bar.SetRequest("GET", "/foo", "10.0.0.1")
	bar.SetCorrelationID("abc<>-1.2_3")

	data := bar.Collect()
	eq(t, data.Get("mock"), []string{"foo"})
	meta := data.Get("__meta")
	eq(t, debugbar.Dig(meta, "id"), bar.CurrentRequestID())
	eq(t, debugbar.Dig(meta, "method"), "GET")
	eq(t, debugbar.Dig(meta, "uri"), "/foo")
	eq(t, debugbar.Dig(meta, "ip"), "10.0.0.1")
	eq(t, debugbar.Dig(meta, "rid"), "abc-1.2_3")
	if utime, ok := debugbar.Dig(meta, "utime").(float64); !ok || utime < 1.0e9 {
		t.Fatal(debugbar.Dig(meta, "utime"))
	}
	if datetime := str(t, debugbar.Dig(meta, "datetime")); len(datetime) != 19 {
		t.Fatal(datetime)
	}
	if got := strings.Join(meta.(debugbar.Object).Keys(), ","); got != "id,datetime,utime,rid,method,uri,ip" {
		t.Fatal(got)
	}

	stored, err := storage.Get(bar.CurrentRequestID())
	must(t, err)
	eq(t, stored, data)
	eq(t, bar.Data(), data)
	if !bar.IsDataPersisted() || bar.Storage() == nil {
		t.Fatal("storage")
	}
}

func TestCorrelationIDIsLimited(t *testing.T) {
	bar := debugbar.New()
	bar.SetCorrelationID(strings.Repeat("a", 100))
	if rid := str(t, bar.CollectMetaData().Get("rid")); len(rid) != 64 {
		t.Fatal(len(rid))
	}
	bar.SetCorrelationID("<>")
	if bar.CollectMetaData().Has("rid") {
		t.Fatal("an empty correlation id is left out")
	}
}

func TestCLIMetaData(t *testing.T) {
	meta := debugbar.New().CollectMetaData()
	eq(t, meta.Get("method"), "CLI")
	eq(t, meta.Get("ip"), "127.0.0.1")
	if meta.Has("rid") {
		t.Fatal("unexpected rid")
	}
}

func TestTimeCollectorCollectsLast(t *testing.T) {
	bar := debugbar.Standard()
	bar.LinkTimeCollector()
	bar.Messages().Info("on the timeline")
	data := bar.Collect()
	if got := strings.Join(data.Keys(), ","); got != "__meta,go,messages,request,time,memory,exceptions" {
		t.Fatal(got)
	}
	eq(t, debugbar.Dig(data, "time", "measures", 0, "label"), "[info]: on the timeline")
	eq(t, debugbar.Dig(data, "time", "measures", 0, "collector"), "messages")
	eq(t, debugbar.Dig(data, "time", "measures", 0, "group"), "Messages")
}

func TestReset(t *testing.T) {
	bar := debugbar.Standard()
	bar.Messages().Info("a")
	id := bar.CurrentRequestID()
	bar.Collect()
	bar.Reset()
	if bar.HasCollected() {
		t.Fatal("still collected")
	}
	if bar.CurrentRequestID() == id {
		t.Fatal("same request id")
	}
	eq(t, debugbar.Dig(bar.Collect(), "messages", "count"), 0)
}

func TestDataAsHeaders(t *testing.T) {
	bar := debugbar.New()
	must(t, bar.AddCollector(mock()))
	headers := bar.DataAsHeaders("phpdebugbar", 4096, 250_000)
	if len(headers) != 1 || headers[0].Name != "phpdebugbar" {
		t.Fatal(headers)
	}
	raw, err := url.PathUnescape(headers[0].Value)
	must(t, err)
	decoded := decode(t, raw)
	eq(t, debugbar.Dig(decoded, "id"), bar.CurrentRequestID())
	eq(t, debugbar.Dig(decoded, "data", "mock"), []string{"foo"})

	chunks := bar.DataAsHeaders("phpdebugbar", 50, 250_000)
	if len(chunks) < 2 || chunks[1].Name != "phpdebugbar-1" {
		t.Fatal(chunks)
	}
	joined := ""
	for _, chunk := range chunks {
		if len(chunk.Value) > 50 {
			t.Fatal(len(chunk.Value))
		}
		joined += chunk.Value
	}
	if joined != headers[0].Value {
		t.Fatal("chunks do not add up")
	}

	tooBig := bar.DataAsHeaders("phpdebugbar", 4096, 10)
	if raw, _ := url.PathUnescape(tooBig[0].Value); !strings.Contains(raw, "Maximum header size exceeded") {
		t.Fatal(raw)
	}
}

func TestSendDataInHeaders(t *testing.T) {
	bar := debugbar.New()
	driver := withSession(bar)
	must(t, bar.AddCollector(mock()))

	bar.SendDataInHeaders()
	if headers := driver.TakeHeaders(); headers[0].Name != "phpdebugbar" {
		t.Fatal(headers)
	}

	// With a storage and the open handler only the id is sent
	bar.SetStorage(debugbar.NewMemoryStorage(100))
	bar.SendDataInHeadersWith(true)
	headers := driver.TakeHeaders()
	if len(headers) != 1 || headers[0] != (debugbar.Header{Name: "phpdebugbar-id", Value: bar.CurrentRequestID()}) {
		t.Fatal(headers)
	}

	bar.SendDataInHeaders()
	if headers := driver.Headers(); headers[0].Name != "phpdebugbar" {
		t.Fatal(headers)
	}
	bar.SetUseOpenHandlerForHeaders(true)
	bar.SendDataInHeaders()
	if headers := driver.TakeHeaders(); len(headers) != 2 || headers[1].Name != "phpdebugbar-id" {
		t.Fatal(headers)
	}
}

func TestStackedDataInSession(t *testing.T) {
	bar := debugbar.New()
	driver := withSession(bar)
	must(t, bar.AddCollector(mock()))
	if bar.HasStackedData() {
		t.Fatal("unexpected stacked data")
	}

	must(t, bar.StackData())
	namespace := bar.StackDataSessionNamespace()
	if namespace != "PHPDEBUGBAR_STACK_DATA" || !driver.HasSessionValue(namespace) || !bar.HasStackedData() {
		t.Fatal("not stacked")
	}

	stacked := bar.StackedData(true)
	if len(stacked) != 1 || stacked[0].ID != bar.CurrentRequestID() {
		t.Fatal(stacked)
	}
	eq(t, stacked[0].Data.Get("mock"), []string{"foo"})
	if driver.HasSessionValue(namespace) || bar.HasStackedData() {
		t.Fatal("not removed")
	}
}

func TestStackedDataInStorage(t *testing.T) {
	bar := debugbar.New()
	driver := withSession(bar)
	bar.SetStorage(debugbar.NewMemoryStorage(100))
	must(t, bar.AddCollector(mock()))
	must(t, bar.StackData())

	id := bar.CurrentRequestID()
	namespace := bar.StackDataSessionNamespace()
	// Only the id is kept in the session
	value, _ := driver.SessionValue(namespace)
	eq(t, value, map[string]any{id: nil})
	eq(t, bar.StackedIDs(false), []string{id})

	bar.SendDataInHeadersWith(true)
	headers := driver.TakeHeaders()
	if headers[1] != (debugbar.Header{Name: "phpdebugbar-stack", Value: `["` + id + `"]`}) {
		t.Fatal(headers)
	}

	// The headers consumed the stack; stack again and read the data back from the storage
	must(t, bar.StackData())
	eq(t, bar.StackedData(true)[0].Data.Get("mock"), []string{"foo"})

	// The session can be forced, even with a storage
	bar.SetStackAlwaysUseSessionStorage(true)
	if !bar.IsStackAlwaysUseSessionStorage() {
		t.Fatal("setting")
	}
	must(t, bar.StackData())
	value, _ = driver.SessionValue(namespace)
	eq(t, debugbar.Dig(value, id, "mock"), []string{"foo"})
}

func TestStackingNeedsASession(t *testing.T) {
	bar := debugbar.New()
	errorIs(t, bar.StackData(), "Session must be started before using stack data in the debug bar")
	if bar.HasStackedData() || len(bar.StackedData(true)) != 0 || len(bar.StackedIDs(true)) != 0 {
		t.Fatal("unexpected stacked data")
	}
}

func TestEditorAndFormatterApplyToCollectors(t *testing.T) {
	bar := debugbar.New()
	bar.SetEditor("vscode")
	bar.SetRemoteReplacements([]debugbar.PathMapping{{Remote: "/nope/remote/", Local: "/local/"}})
	bar.SetDataFormatter(debugbar.NewDataFormatter(debugbar.VarDumperText))

	// Applied to collectors added later
	config := debugbar.NewConfigCollector("", nil)
	must(t, bar.AddCollector(config))
	links := config.EditorLinks()
	if links.Template() != "vscode://file/%f:%l" || len(links.Replacements()) != 1 {
		t.Fatal(links)
	}
	if config.Formatter().IsJSON() {
		t.Fatal("formatter not applied")
	}

	// ... and to existing ones
	bar.SetEditorTemplate("x://%f", true)
	if template := config.EditorLinks().Template(); !strings.HasPrefix(template, "javascript:") {
		t.Fatal(template)
	}
	bar.SetEditor("unknown")
	if template := config.EditorLinks().Template(); !strings.HasPrefix(template, "javascript:") {
		t.Fatal("unknown editors are ignored")
	}
}

func TestContext(t *testing.T) {
	if _, ok := debugbar.FromContext(context.Background()); ok {
		t.Fatal("unexpected debug bar")
	}
	bar := debugbar.New()
	got, ok := debugbar.FromContext(debugbar.NewContext(context.Background(), bar))
	if !ok || got != bar {
		t.Fatal("debug bar not found in context")
	}
}

type fixedID string

func (id fixedID) Generate() string { return string(id) }

func TestRequestIDGenerator(t *testing.T) {
	bar := debugbar.New()
	bar.SetRequestIDGenerator(fixedID("fixed"))
	if bar.CurrentRequestID() != "fixed" {
		t.Fatal(bar.CurrentRequestID())
	}
}

func TestConcurrentUse(t *testing.T) {
	bar := debugbar.Standard()
	queries := debugbar.NewQueryCollector("")
	must(t, bar.AddCollector(queries))
	must(t, bar.AddCollector(debugbar.NewHTTPCollector("")))
	bar.SetStorage(debugbar.NewMemoryStorage(10))
	bar.LinkTimeCollector()
	bar.Time().MergeRepeatedMeasures()
	renderer := debugbar.NewJavascriptRenderer()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				bar.Messages().Log("info", "message {n}", map[string]any{"n": j})
				bar.Time().Measure("work", func() {})
				bar.Exceptions().AddWarning("notice", "careful", "a.go", j%3)
				queries.AddStatement(debugbar.NewTracedStatement("select ?").WithParams(j).End(1))
				bar.SetEditor("vscode")
				renderer.SetTheme("dark").IgnoreCollector("nope")
				_ = renderer.Render(bar, true, true)
				_ = bar.Collect()
				_ = bar.ResponseHeaders()
			}
		}()
	}
	wg.Wait()
	eq(t, debugbar.Dig(bar.Collect(), "messages", "count"), 160)
}
