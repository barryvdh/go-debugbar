package debugbar

import (
	"errors"
	"strings"
	"testing"
)

func TestAddsMessages(t *testing.T) {
	c := NewMessagesCollector("")
	c.AddMessage("foobar", "info")
	msgs := c.Messages()
	if len(msgs) != 1 {
		t.Fatal(len(msgs))
	}
	eq(t, msgs[0].Get("message"), "foobar")
	eq(t, msgs[0].Get("label"), "info")
	eq(t, msgs[0].Get("is_string"), true)
	eq(t, msgs[0].Get("context"), nil)
	if got := strings.Join(msgs[0].Keys(), ","); got != "message,message_html,message_json,is_string,context,context_json,label,time,xdebug_link" {
		t.Fatal(got)
	}
}

func TestLevelHelpers(t *testing.T) {
	c := NewMessagesCollector("")
	c.Emergency("a")
	c.Alert("a")
	c.Critical("a")
	c.Error(errors.New("failed"))
	c.Warning("a")
	c.Notice("a")
	c.Info("a")
	c.Debug("a")
	var labels []string
	for _, m := range c.Messages() {
		labels = append(labels, str(t, m.Get("label")))
	}
	if got := strings.Join(labels, ","); got != "emergency,alert,critical,error,warning,notice,info,debug" {
		t.Fatal(got)
	}
	eq(t, c.Messages()[3].Get("message"), "failed")
}

func TestStructuredMessagesUseJSON(t *testing.T) {
	c := NewMessagesCollector("")
	c.AddMessage(map[string]any{"toto": []string{"titi"}}, "debug")
	c.AddMessage(42, "debug")
	msgs := c.Messages()
	eq(t, msgs[0].Get("message"), nil)
	eqJSON(t, msgs[0].Get("message_json"), `{"toto": ["titi"]}`)
	eq(t, msgs[0].Get("is_string"), false)
	eq(t, msgs[1].Get("message"), "42")
	eq(t, msgs[1].Get("message_json"), nil)
}

func TestTextDumperRendersValuesAsText(t *testing.T) {
	c := NewMessagesCollector("")
	c.SetFormatter(NewDataFormatter(VarDumperText))
	c.AddMessageWithContext([]string{"a"}, "info", map[string]any{"html": "<b>"})
	msgs := c.Messages()
	eq(t, msgs[0].Get("message"), "array(1)")
	eqJSON(t, msgs[0].Get("context"), `{"html": "&lt;b&gt;"}`)
	eq(t, msgs[0].Get("context_json"), nil)
}

func TestContextAndInterpolation(t *testing.T) {
	c := NewMessagesCollector("")
	c.Log("info", "Hello {name}! {missing} {n}", Object{
		{Key: "name", Value: "World"},
		{Key: "location", Value: "Earth"},
		{Key: "n", Value: 3},
	})
	msg := c.Messages()[0]
	eq(t, msg.Get("message"), "Hello World! {missing} 3")
	eqJSON(t, msg.Get("context"), `{"name": null, "location": null, "n": null}`)
	eqJSON(t, msg.Get("context_json"), `{"name": "World", "location": "Earth", "n": 3}`)
	if got := strings.Join(msg.Get("context_json").(Object).Keys(), ","); got != "name,location,n" {
		t.Fatal(got)
	}
}

func TestInterpolatesComplexValues(t *testing.T) {
	context := toObject(mustDecode(t, `{"a": [1, 2], "b": null, "c": true}`))
	if got := Interpolate("{a}|{b}|{c}|{", context); got != "array[1,2]||true|{" {
		t.Fatal(got)
	}
}

func TestMessageLinks(t *testing.T) {
	c := NewMessagesCollector("")
	c.AddLink("Docs <1>", `https://example.com/?a=1&b="2"`, "info")
	msg := c.Messages()[0]
	eq(t, msg.Get("message"), `Docs <1>: https://example.com/?a=1&b="2"`)
	eq(t, msg.Get("message_html"), `<a href="https://example.com/?a=1&amp;b=&quot;2&quot;" target="_blank" class="phpdebugbar-widgets-external-link">Docs &lt;1&gt;</a>`)
}

func TestAggregatesOtherCollectors(t *testing.T) {
	a := NewMessagesCollector("")
	b := NewMessagesCollector("other")
	a.AddMessage("first", "info")
	b.AddMessage("second", "info")
	a.Aggregate(b)
	msgs := a.Messages()
	if len(msgs) != 2 {
		t.Fatal(len(msgs))
	}
	eq(t, msgs[1].Get("message"), "second")
	eq(t, msgs[1].Get("collector"), "other")
	eq(t, Dig(collect(a), "count"), 2)
	if b.Messages()[0].Has("collector") {
		t.Fatal("the aggregated collector must not be changed")
	}
}

// logThrough stands in for a logger that wraps the collector.
func logThrough(c *MessagesCollector, message string) {
	c.Info(message)
}

func TestFileTraceLinks(t *testing.T) {
	c := NewMessagesCollector("")
	c.CollectFileTrace(true)
	c.ConfigureEditorLinks(func(l *EditorLinks) { l.SetEditor("vscode") })
	c.Info("here")
	link := c.Messages()[0].Get("xdebug_link")
	eq(t, Dig(link, "filename"), "collector_messages_test.go")
	if url := str(t, Dig(link, "url")); !strings.HasPrefix(url, "vscode://file/") {
		t.Fatal(url)
	}

	c.SetCallerSkip(1)
	logThrough(c, "there")
	second := c.Messages()[1].Get("xdebug_link")
	eq(t, Dig(second, "filename"), "collector_messages_test.go")
	if Dig(second, "line") == Dig(link, "line") {
		t.Fatal("expected the line of the logThrough call")
	}
}

func TestMessagesResetAndClear(t *testing.T) {
	c := NewMessagesCollector("")
	c.Info("a")
	c.Clear()
	if len(c.Messages()) != 0 {
		t.Fatal("not cleared")
	}
	c.Info("a")
	c.Reset()
	eq(t, Dig(collect(c), "count"), 0)
	eqJSON(t, Dig(collect(c), "messages"), `[]`)
	if c.Name() != "messages" || NewMessagesCollector("cache").Widgets()[1].Name != "cache:badge" {
		t.Fatal("names")
	}
}
