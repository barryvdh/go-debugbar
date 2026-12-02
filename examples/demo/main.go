// Demo application: run `go run ./examples/demo` and open
// http://localhost:8000.
package main

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	debugbar "github.com/barryvdh/go-debugbar"
)

// newDebugBar builds the debug bar for a request: the standard collectors
// plus a few more.
func newDebugBar() *debugbar.DebugBar {
	bar := debugbar.Standard()
	counter := debugbar.NewObjectCountCollector("", "")
	counter.CollectCountSummary(true)
	counter.SetKeyMap([]string{"Retrieved", "Saved", "Deleted"})
	for _, collector := range []debugbar.DataCollector{
		debugbar.NewQueryCollector(""),
		debugbar.NewTemplateCollector(),
		debugbar.NewHTTPCollector(""),
		counter,
	} {
		if err := bar.AddCollector(collector); err != nil {
			panic(err)
		}
	}

	bar.SetEditor("vscode")
	bar.LinkTimeCollector()
	bar.Messages().CollectFileTrace(true)
	bar.Time().ShowMemoryUsage()
	return bar
}

// user is a row of the pretend database.
type user struct {
	Name, Email string
}

// runQueries reports a few statements. The module has no dependencies, so
// there is no real database: the statements run against a slice.
func runQueries(bar *debugbar.DebugBar) error {
	queries, ok := debugbar.Get[*debugbar.QueryCollector](bar, "queries")
	if !ok {
		return nil
	}
	queries.SetSlowThreshold(5 * time.Millisecond)
	var users []user

	err := queries.Trace(
		"create table users (id integer primary key, name varchar, email varchar)",
		nil,
		func() (int64, error) { return 0, nil },
	)
	if err != nil {
		return err
	}
	for _, u := range []user{{"foo", "foo@example.com"}, {"bar", "bar@example.com"}} {
		err := queries.Trace(
			"insert into users (name, email) values (?, ?)",
			[]any{u.Name, u.Email},
			func() (int64, error) {
				users = append(users, u)
				return 1, nil
			},
		)
		if err != nil {
			return err
		}
	}
	var names []string
	err = queries.Trace(
		"select name from users where name like ?",
		[]any{"%o%"},
		func() (int64, error) {
			time.Sleep(time.Millisecond)
			for _, u := range users {
				if strings.Contains(u.Name, "o") {
					names = append(names, u.Name)
				}
			}
			return int64(len(names)), nil
		},
	)
	if err != nil {
		return err
	}
	if counter, ok := debugbar.Get[*debugbar.ObjectCountCollector](bar, "counter"); ok {
		counter.CountClass("User", len(names), "Retrieved")
		counter.CountClass("User", 2, "Saved")
		counter.CountClass("Session", 1, "Deleted")
	}

	// A failing statement, reported with a named binding
	statement := debugbar.NewTracedStatement("select * from missing_table where id = :id").
		WithNamedParams(debugbar.Object{{Key: ":id", Value: 1}})
	queries.AddStatement(statement.Fail("1", "no such table: missing_table"))
	return nil
}

func layout(content string) string {
	return `<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>Go DebugBar Demo</title>
    <style>body { font-family: sans-serif; margin: 2rem; }</style>
</head>
<body>
    <h1>Go DebugBar Demo</h1>
    ` + content + `
    <script>
        document.querySelectorAll('.ajax').forEach(el => el.addEventListener('click', event => {
            event.preventDefault();
            fetch(el.href).then(r => r.text()).then(text => {
                document.getElementById('ajax-result').textContent = text;
            });
        }));
    </script>
</body>
</html>`
}

func index(w http.ResponseWriter, r *http.Request) {
	bar := debugbar.FromRequest(r)
	messages := bar.Messages()
	timeline := bar.Time()
	_, file, _, _ := runtime.Caller(0)

	messages.Log("info", "Hello {name}!", map[string]any{"name": "World", "location": "Earth"})
	messages.AddLink("Checkout the documentation on phpdebugbar.com", "https://phpdebugbar.com", "info")

	timeline.StartMeasure("op1", "sleep 3ms")
	time.Sleep(3 * time.Millisecond)
	timeline.StartMeasure("op2", "sleep 4ms")
	time.Sleep(2 * time.Millisecond)
	_ = timeline.StopMeasureWith("op1", map[string]any{"foo": "bar"})
	time.Sleep(2 * time.Millisecond)
	_ = timeline.StopMeasure("op2")

	messages.Warning("This is a demo")
	messages.AddMessageWithContext(map[string]any{"toto": []string{"titi"}}, "debug", map[string]any{"foo": "bar"})
	query := map[string]string{}
	for key, values := range r.URL.Query() {
		query[key] = strings.Join(values, ", ")
	}
	messages.AddMessage(map[string]any{
		"query": query,
		"nested": map[string]any{
			"list":     []any{1, 2.5, true, nil},
			"password": "not masked in messages",
		},
	}, "debug")
	messages.AddMessage("welcome!", "success")
	messages.Critical("panic!")
	messages.Info("<!--<script>")
	messages.AddMessageWithContext("Context with HTML", "info", map[string]any{"html": `<img class="xss-probe" src="x">`})

	if err := runQueries(bar); err != nil {
		bar.Exceptions().AddError(err)
	}

	if templates, ok := debugbar.Get[*debugbar.TemplateCollector](bar, "templates"); ok {
		templates.AddTemplate("index.html", debugbar.Object{
			{Key: "foo", Value: "bar"},
			{Key: "items", Value: map[string]int{"a": 1, "b": 2}},
		}, "html", file)
		templates.AddTemplate("partials/link.html", map[string]any{"demo": true}, "html", file)
		templates.AddTemplate("partials/link.html", map[string]any{"demo": true}, "html", file)
	}

	if outgoing, ok := debugbar.Get[*debugbar.HTTPCollector](bar, "http"); ok {
		outgoing.AddRequest("GET", "https://proxy.golang.org/github.com/barryvdh/go-debugbar/@v/list", http.StatusOK, 6840*time.Microsecond, debugbar.Object{
			{Key: "response", Value: map[string]any{"versions": []string{"v0.1.0"}}},
			{Key: "headers", Value: map[string]string{
				"Content-Type":  "text/plain",
				"Authorization": "Bearer secret-token-value",
			}},
		})
	}

	var content string
	timeline.Measure("render", func() {
		content = layout(`<h2>AJAX</h2>
    <ul>
        <li><a href="/ajax" class="ajax">load content with fetch()</a></li>
        <li><a href="/ajax-exception" class="ajax">load ajax content with exception</a></li>
    </ul>
    <pre id="ajax-result"></pre>
    <h2>Stack</h2>
    <ul>
        <li><a href="/redirect">perform a redirect</a></li>
    </ul>`)
	})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, content)
}

func ajax(w http.ResponseWriter, r *http.Request) {
	debugbar.FromRequest(r).Messages().Info("hello from ajax")
	fmt.Fprint(w, "hello from AJAX")
}

func ajaxException(w http.ResponseWriter, r *http.Request) {
	exceptions := debugbar.FromRequest(r).Exceptions()
	exceptions.CaptureBacktrace(true)
	exceptions.AddError(fmt.Errorf("loading the content: %w", errors.New("Something failed!")))
	http.Error(w, "error from AJAX", http.StatusInternalServerError)
}

func redirect(w http.ResponseWriter, r *http.Request) {
	debugbar.FromRequest(r).Messages().Info("message from the page that redirected")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func main() {
	// Stored requests go next to this file when run from the source tree
	profiles := filepath.Join("examples", "demo", "profiles")
	if _, file, _, ok := runtime.Caller(0); ok {
		if _, err := os.Stat(file); err == nil {
			profiles = filepath.Join(filepath.Dir(file), "profiles")
		}
	}

	middleware := debugbar.NewMiddleware().
		SetStorage(debugbar.NewFileStorage(profiles)).
		SetFactory(newDebugBar)
	middleware.Renderer().
		SetAjaxHandlerEnableTab(true).
		SetHideEmptyTabs(true)

	mux := http.NewServeMux()
	mux.HandleFunc("/{$}", index)
	mux.HandleFunc("/ajax", ajax)
	mux.HandleFunc("/ajax-exception", ajaxException)
	mux.HandleFunc("/redirect", redirect)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}
	fmt.Printf("Demo running on http://localhost:%s\n", port)
	log.Fatal(http.ListenAndServe("127.0.0.1:"+port, middleware.Wrap(mux)))
}
