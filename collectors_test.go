package debugbar

import (
	"strings"
	"testing"
	"time"
)

func TestMemoryCollector(t *testing.T) {
	c := NewMemoryCollector()
	data := collect(c)
	eq(t, Dig(data, "peak_usage"), c.PeakUsage())
	if num(t, Dig(data, "peak_usage")) <= 0 {
		t.Fatal("expected a heap in use")
	}
	if !strings.HasSuffix(str(t, Dig(data, "peak_usage_str")), "B") {
		t.Fatal(Dig(data, "peak_usage_str"))
	}
	if c.Widgets()[0].Name != "memory" {
		t.Fatal(c.Widgets())
	}

	c.ResetMemoryBaseline()
	c.SetPrecision(2)
	keep := make([]byte, 8<<20)
	c.UpdatePeakUsage()
	if c.PeakUsage() < 4<<20 {
		t.Fatalf("expected the allocation to show up, got %d", c.PeakUsage())
	}
	_ = keep[0]
}

func TestGoInfoCollector(t *testing.T) {
	c := NewGoInfoCollector()
	if version := str(t, Dig(collect(c), "version")); !strings.HasPrefix(version, "go") && !strings.HasPrefix(version, "devel") {
		t.Fatal(version)
	}
	eq(t, c.Widgets()[0].Options.Get("map"), "go.version")
}

func TestGroupsRepeatedTemplates(t *testing.T) {
	c := NewTemplateCollector()
	data := mustDecode(t, `{"foo": "bar", "items": {"a": {"deep": {"er": 1}}}}`)
	c.AddTemplate("index.html", data, "tera", "templates/index.html")
	c.AddTemplate("index.html", data, "tera", "templates/index.html")
	c.AddTemplate("docs.html", nil, "tera", "")
	out := collect(c)
	eq(t, Dig(out, "nb_templates"), 3)
	templates := array(t, Dig(out, "templates"))
	if len(templates) != 2 {
		t.Fatal(len(templates))
	}
	eq(t, Dig(templates[0], "name"), "2x index.html")
	eq(t, Dig(templates[0], "render_count"), 2)
	eq(t, Dig(templates[0], "param_count"), 2)
	eq(t, Dig(templates[0], "type"), "tera")
	eqJSON(t, Dig(templates[0], "params", "items"), `{"a": {"deep": {"_cut": 1}}}`)
	eq(t, Dig(templates[1], "name"), "1x docs.html")
	eqJSON(t, Dig(templates[1], "params"), `{}`)
	c.Reset()
	eq(t, Dig(collect(c), "count"), 0)
}

func TestTemplateKeysOnlyNoGroupingAndExcludes(t *testing.T) {
	c := NewTemplateCollectorWith(CollectKeys, []string{"/vendor/"}, GroupAbove(5))
	c.ConfigureEditorLinks(func(l *EditorLinks) { l.SetEditor("vscode") })
	data := map[string]any{"foo": "bar"}
	c.AddTemplate("a", data, "", "/nope/views/a.html")
	c.AddTemplate("a", data, "", "")
	c.AddTemplate("skipped", data, "", `C:\app\vendor\x.html`)
	out := collect(c)
	eq(t, Dig(out, "count"), 2)
	eq(t, Dig(out, "templates", 0, "name"), "a")
	eq(t, Dig(out, "templates", 0, "type"), nil)
	eqJSON(t, Dig(out, "templates", 0, "params"), `["foo"]`)
	eq(t, Dig(out, "templates", 0, "xdebug_link", "filename"), "a.html")
	eq(t, Dig(out, "templates", 0, "xdebug_link", "line"), "?")

	c = NewTemplateCollectorWith(CollectNothing, nil, GroupNever)
	c.AddTemplate("a", data, "", "")
	c.AddTemplate("a", data, "", "")
	out = collect(c)
	eq(t, Dig(out, "templates", 0, "param_count"), nil)
	eqJSON(t, Dig(out, "templates", 0, "params"), `[]`)
	eq(t, Dig(out, "templates", 1, "name"), "a")
}

func TestHTTPCollector(t *testing.T) {
	timeline := NewTimeDataCollector()
	c := NewHTTPCollector("")
	c.SetTimeCollector(timeline)
	c.AddRequest("GET", "https://example.com", 200, 6840*time.Microsecond,
		mustDecode(t, `{"headers": {"Authorization": "Bearer abcdefgh", "Accept": "*/*"}}`))
	c.AddRequest("POST", "https://example.com", 0, 0, nil)
	data := collect(c)
	eq(t, Dig(data, "nb_requests"), 2)
	eq(t, Dig(data, "requests", 0, "status"), 200)
	eq(t, Dig(data, "requests", 0, "duration"), "6.84ms")
	eqJSON(t, Dig(data, "requests", 0, "details", "headers"), `{"Authorization": "Be***gh", "Accept": "*/*"}`)
	eq(t, Dig(data, "requests", 1, "status"), nil)
	eq(t, Dig(data, "requests", 1, "duration"), nil)
	eqJSON(t, Dig(data, "requests", 1, "details"), `{}`)

	m := timeline.Measures()
	eq(t, m[0].Get("label"), "GET https://example.com")
	eq(t, m[0].Get("group"), "Http")
	eq(t, m[0].Get("duration_str"), "6.84ms")
	c.Reset()
	eq(t, Dig(collect(c), "nb_requests"), 0)
}

func TestRequestCollectsAndMasks(t *testing.T) {
	c := NewRequestDataCollector()
	c.Set("uri", "/foo?bar=1")
	c.Set("query", map[string]any{"bar": "1", "token": "abcdefghijkl"})
	c.Set("headers", map[string]string{"accept": "*/*", "cookie": "session=abcdefgh", "authorization": "Bearer abcdefgh"})
	c.Set("custom", "visible")
	c.HideKeys("custom")
	data := collect(c)
	eq(t, Dig(data, "data", "uri"), "/foo?bar=1")
	eqJSON(t, Dig(data, "data", "query"), `{"bar": "1", "token": "ab***kl"}`)
	eqJSON(t, Dig(data, "data", "headers"), `{"accept": "*/*", "cookie": "se***gh", "authorization": "Be***gh"}`)
	eq(t, Dig(data, "data", "custom"), "vi***")
	eq(t, Dig(data, "badge"), nil)

	c.SetData(map[string]any{"only": 1})
	eqJSON(t, Dig(collect(c), "data"), `{"only": 1}`)
	c.Reset()
	eqJSON(t, Dig(collect(c), "data"), `{}`)
}

func TestRequestURIIndicator(t *testing.T) {
	c := NewRequestDataCollector()
	if len(c.Widgets()) != 2 {
		t.Fatal(c.Widgets())
	}
	c.SetShowURIIndicator(true)
	var names []string
	for _, w := range c.Widgets() {
		names = append(names, w.Name)
	}
	if got := strings.Join(names, ","); got != "request,request:badge,request_uri,request_uri:tooltip" {
		t.Fatal(got)
	}
}

func TestConfigCollectsAndMasks(t *testing.T) {
	c := NewConfigCollector("", mustDecode(t, `{"s": "bar", "a": [], "o": {"k": 1}, "db_password": "hunter2"}`))
	eqJSON(t, collect(c), `{"s": "bar", "a": [], "o": {"k": 1}, "db_password": "hu***"}`)
	eq(t, c.Widgets()[0].Options.Get("widget"), "PhpDebugBar.Widgets.JsonVariableListWidget")
	eq(t, c.Name(), "config")
}

func TestConfigTextDumperAndName(t *testing.T) {
	c := NewConfigCollector("settings", map[string]any{"n": 1, "a": []int{1}})
	c.SetFormatter(NewDataFormatter(VarDumperText))
	eq(t, c.Name(), "settings")
	eqJSON(t, collect(c), `{"n": "1", "a": "[\n  1\n]"}`)
	eq(t, c.Widgets()[0].Options.Get("widget"), "PhpDebugBar.Widgets.VariableListWidget")
	eq(t, c.Widgets()[0].Options.Get("map"), "settings")
}

func TestConfigSetDataAndReset(t *testing.T) {
	c := NewConfigCollector("", nil)
	c.SetData(struct {
		A int `json:"a"`
	}{1})
	eqJSON(t, collect(c), `{"a": 1}`)
	c.Reset()
	eqJSON(t, collect(c), `{}`)
}

func TestObjectCountCountsAndSorts(t *testing.T) {
	c := NewObjectCountCollector("", "")
	c.CollectCountSummary(true)
	c.Count("User")
	c.CountClass("Post", 2, "retrieved")
	c.CountClass("Post", 1, "saved")
	c.CountType(time.Second)
	data := collect(c)
	eq(t, Dig(data, "count"), 5)
	eq(t, Dig(data, "is_counter"), true)
	if keys := Dig(data, "data").(Object).Keys(); strings.Join(keys, ",") != "Post,User,time.Duration" {
		t.Fatal(keys)
	}
	eqJSON(t, Dig(data, "data", "Post"), `{"retrieved": 2, "saved": 1}`)
	eqJSON(t, Dig(data, "data", "time.Duration"), `{"value": 1}`)
	eqJSON(t, Dig(data, "badges"), `{"value": 2, "retrieved": 2, "saved": 1}`)
	eqJSON(t, Dig(data, "key_map"), `{"value": "Count"}`)
	c.SetKeyMap([]string{"retrieved", "saved"})
	eqJSON(t, Dig(collect(c), "key_map"), `["retrieved", "saved"]`)
	c.Reset()
	eq(t, Dig(collect(c), "count"), 0)
}

func TestAggregatedAddCollector(t *testing.T) {
	c := NewAggregatedCollector("test", "", SortNone)
	c.AddCollector(mockCollector{"mock", []any{}})
	c.AddCollector(mockCollector{"mock", []any{}})
	if len(c.Collectors()) != 1 {
		t.Fatal(c.Collectors())
	}
	if _, ok := c.Collector("mock"); !ok {
		t.Fatal("missing collector")
	}
	if _, ok := c.Collector("nope"); ok {
		t.Fatal("unexpected collector")
	}
}

func TestAggregatedCollects(t *testing.T) {
	c := NewAggregatedCollector("test", "", SortNone)
	c.AddCollector(mockCollector{"m1", []string{"foo", "bar"}})
	c.AddCollector(mockCollector{"m2", []string{"bar", "foo"}})
	eqJSON(t, collect(c), `["foo", "bar", "bar", "foo"]`)
}

func TestAggregatedMergesProperty(t *testing.T) {
	c := NewAggregatedCollector("test", "foo", SortNone)
	c.AddCollector(mockCollector{"m1", mustDecode(t, `{"foo": ["bar"], "id": 1}`)})
	c.AddCollector(mockCollector{"m2", mustDecode(t, `{"foo": ["foo"], "id": 2}`)})
	c.AddCollector(mockCollector{"m3", mustDecode(t, `{"id": 3}`)})
	eqJSON(t, collect(c), `["bar", "foo"]`)
}

func TestAggregatedSorts(t *testing.T) {
	c := NewAggregatedCollector("test", "", SortBy("foo"))
	c.AddCollector(mockCollector{"m1", mustDecode(t, `[{"foo": 1, "id": 1}, {"foo": 5, "id": 1}]`)})
	c.AddCollector(mockCollector{"m2", mustDecode(t, `[{"foo": 4, "id": 2}, {"foo": 3, "id": 2}]`)})
	eqJSON(t, collect(c), `[{"foo": 1, "id": 1}, {"foo": 3, "id": 2}, {"foo": 4, "id": 2}, {"foo": 5, "id": 1}]`)

	c = NewAggregatedCollector("test", "ignored", SortNone)
	c.SetSort(SortValues)
	c.SetMergeProperty("")
	c.AddCollector(mockCollector{"m1", []string{"b", "c"}})
	c.AddCollector(mockCollector{"m2", []string{"a"}})
	eqJSON(t, collect(c), `["a", "b", "c"]`)
}

func TestAggregatedMergesObjects(t *testing.T) {
	c := NewAggregatedCollector("test", "", SortNone)
	c.AddCollector(mockCollector{"m1", map[string]any{"a": 1}})
	c.AddCollector(mockCollector{"m2", map[string]any{"b": 2}})
	eqJSON(t, collect(c), `{"a": 1, "b": 2}`)

	messages := NewMessagesCollector("mails")
	messages.Info("sent")
	c.AddCollector(messages)
	c.Reset()
	if len(messages.Messages()) != 0 {
		t.Fatal("aggregated collectors are reset")
	}
}

func TestLocalizationCollector(t *testing.T) {
	c := NewLocalizationCollector("en_US", "messages")
	c.SetLocale("nl_NL")
	c.SetDomain("app")
	eqJSON(t, collect(c), `{"locale": "nl_NL", "domain": "app"}`)

	t.Setenv("LC_ALL", "")
	t.Setenv("LC_MESSAGES", "fr_FR")
	t.Setenv("TEXTDOMAIN", "site")
	eqJSON(t, collect(NewLocalizationCollectorFromEnv()), `{"locale": "fr_FR", "domain": "site"}`)
	if len(c.Widgets()) != 2 {
		t.Fatal(c.Widgets())
	}
}

func TestRequestIDsAreUniqueAndSortable(t *testing.T) {
	var generator DefaultRequestIDGenerator
	a := generator.Generate()
	time.Sleep(2 * time.Millisecond)
	b := generator.Generate()
	if len(a) != 32 || strings.Trim(a, "0123456789abcdef") != "" {
		t.Fatal(a)
	}
	if a >= b {
		t.Fatalf("%s is not before %s", a, b)
	}
}
