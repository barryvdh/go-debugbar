package debugbar

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCollectsStatements(t *testing.T) {
	base := time.Unix(100, 0)
	c := NewQueryCollector("")
	c.SetSlowThreshold(500 * time.Millisecond)
	c.AddStatement(NewTracedStatement("select * from users where id = ? and name = ?").
		WithParams(1, "Alice").
		End(3).
		WithTimes(base, base.Add(250*time.Millisecond)))
	c.AddStatement(NewTracedStatement("update users set name = :name").
		WithNamedParams(map[string]any{":name": "x"}).
		OnConnection("replica").
		Fail("23000", "constraint failed").
		WithTimes(base.Add(time.Second), base.Add(1750*time.Millisecond)))
	data := collect(c)
	eq(t, Dig(data, "nb_statements"), 2)
	eq(t, Dig(data, "nb_failed_statements"), 1)
	eq(t, Dig(data, "accumulated_duration"), 1.0)
	eq(t, Dig(data, "accumulated_duration_str"), "1s")

	first := Dig(data, "statements", 0)
	eq(t, Dig(first, "sql"), "select * from users where id = 1 and name = 'Alice'")
	eqJSON(t, Dig(first, "params"), `{"0": 1, "1": "Alice"}`)
	eq(t, Dig(first, "row_count"), 3)
	eq(t, Dig(first, "is_success"), true)
	eq(t, Dig(first, "error_code"), "0")
	eq(t, Dig(first, "slow"), false)
	eq(t, Dig(first, "start_percent"), 0.0)
	eq(t, Dig(first, "width_percent"), 25.0)
	eq(t, Dig(first, "connection"), "default")
	if filename := str(t, Dig(first, "filename")); !strings.HasPrefix(filename, "collector_query_test.go:") {
		t.Fatal(filename)
	}

	second := Dig(data, "statements", 1)
	eq(t, Dig(second, "sql"), "update users set name = 'x'")
	eqJSON(t, Dig(second, "params"), `{":name": "x"}`)
	eq(t, Dig(second, "is_success"), false)
	eq(t, Dig(second, "error_code"), "23000")
	eq(t, Dig(second, "error_message"), "constraint failed")
	eq(t, Dig(second, "slow"), true)
	eq(t, Dig(second, "start_percent"), 25.0)
	eq(t, Dig(second, "connection"), "replica")

	statements := c.Statements()
	if statements[0].SQL() != "select * from users where id = ? and name = ?" || statements[0].Duration() != 250*time.Millisecond || !statements[0].IsSuccess() {
		t.Fatal("statement getters")
	}
}

func TestStatementSource(t *testing.T) {
	c := NewQueryCollector("db")
	c.ConfigureEditorLinks(func(l *EditorLinks) { l.SetEditor("vscode") })
	c.SetDurationBackground(false)
	c.AddStatement(NewTracedStatement("select 1").WithLocation("/nope/app/users.go", 12).WithType("explain").End(1))
	c.AddStatement(NewTracedStatement("select 2").WithSource(&Source{Name: "app/models/user.go", Line: 3}).End(1))
	c.AddStatement(NewTracedStatement("select 3").WithSource(nil).End(1))
	data := collect(c)
	eq(t, Dig(data, "statements", 0, "filename"), "users.go:12")
	eq(t, Dig(data, "statements", 0, "xdebug_link", "url"), "vscode://file/%2Fnope%2Fapp%2Fusers.go:12")
	eq(t, Dig(data, "statements", 0, "type"), "explain")
	eq(t, Dig(data, "statements", 1, "filename"), "user.go:3")
	eq(t, Dig(data, "statements", 1, "xdebug_link"), nil)
	eq(t, Dig(data, "statements", 2, "filename"), nil)
	if Dig(data, "statements", 0).(Object).Has("width_percent") {
		t.Fatal("unexpected duration background")
	}
	eq(t, c.Widgets()[1].Options.Get("map"), "db.nb_statements")
}

func TestTraceRecordsSuccessAndFailure(t *testing.T) {
	c := NewQueryCollector("")
	c.SetRenderSQLWithParams(false)
	if err := c.Trace("select ?", []any{1}, func() (int64, error) { return 2, nil }); err != nil {
		t.Fatal(err)
	}
	failure := errors.New("nope")
	if err := c.Trace("boom", nil, func() (int64, error) { return 0, failure }); err != failure {
		t.Fatal(err)
	}
	data := collect(c)
	eq(t, Dig(data, "statements", 0, "sql"), "select ?")
	eq(t, Dig(data, "statements", 0, "row_count"), 2)
	eq(t, Dig(data, "statements", 1, "error_message"), "nope")
	if filename := str(t, Dig(data, "statements", 0, "filename")); !strings.HasPrefix(filename, "collector_query_test.go:") {
		t.Fatal(filename)
	}
	c.Reset()
	eq(t, Dig(collect(c), "nb_statements"), 0)
}

func TestStatementsShowOnTheTimeline(t *testing.T) {
	timeline := NewTimeDataCollector()
	c := NewQueryCollector("")
	c.SetTimeCollector(timeline)
	c.AddStatement(NewTracedStatement("select 1").End(1))
	c.AddStatement(NewTracedStatement("select 2").OnConnection("replica").End(1))
	m := timeline.Measures()
	eq(t, m[0].Get("label"), "select 1")
	eq(t, m[0].Get("collector"), "queries")
	eq(t, m[0].Get("group"), "queries")
	eq(t, m[1].Get("group"), "queries replica")
}
