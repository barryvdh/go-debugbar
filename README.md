# Go Debug Bar

Displays a debug bar in the browser with information from your Go web application.
A port of [php-debugbar](https://github.com/php-debugbar/php-debugbar): the data
collectors and server side are rewritten in Go, the JavaScript frontend is the same.

- Collectors for messages, timeline, memory, errors, database queries, templates,
  outgoing HTTP requests, request data, config and counters
- Captures AJAX requests and keeps data across redirects
- Stores previous requests (memory or files) and lets you open them from the bar
- Standard library only, with a middleware for `net/http`
- Easy to extend with your own collectors

> The debug bar exposes application internals. Only enable it in development.

## Installation

```sh
go get github.com/barryvdh/go-debugbar
```

Requires Go 1.22 or later. The module has no dependencies.

## Quick start with net/http

```go
package main

import (
	"fmt"
	"net/http"

	debugbar "github.com/barryvdh/go-debugbar"
)

func index(w http.ResponseWriter, r *http.Request) {
	debugbar.FromRequest(r).Messages().Info("hello world!")
	w.Header().Set("Content-Type", "text/html")
	fmt.Fprint(w, "<html><body><h1>Hi</h1></body></html>")
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("/", index)

	middleware := debugbar.NewMiddleware().SetEnabled(true) // only in development
	http.ListenAndServe("127.0.0.1:8000", middleware.Wrap(mux))
}
```

The middleware creates a `DebugBar` for every request and:

- injects the bar into HTML documents,
- adds a `phpdebugbar-id` header to other responses, which the frontend uses to load
  the data of AJAX requests,
- carries data across redirects,
- serves the assets and stored requests under `/_debugbar`.

Handlers get the debug bar with `debugbar.FromRequest(r)`, which never returns nil
(without the middleware it is a detached bar), or with
`debugbar.FromContext(r.Context())` to know whether there is one.

Use `SetFactory` to add your own collectors, `SetStorage` to pick a storage backend
(`nil` sends the data in headers instead), `SetPrefix` to move the internal routes and
`Renderer()` to change the look.

The response is buffered until the handler returns, so the bar or the headers can be
added. A handler that flushes or hijacks the connection is passed through untouched:
its data is still stored and the frontend loads it afterwards.

Run the demo with:

```sh
go run ./examples/demo
```

## Using it without the middleware

```go
bar := debugbar.Standard()
bar.Messages().Info("hello world!")

renderer := debugbar.NewJavascriptRenderer()
html := "<html><head>" + renderer.RenderHead(bar) + "</head><body>..." +
	renderer.Render(bar, true, true) + "</body></html>"
```

Without further settings the CSS and JavaScript are inlined in the page. Set
`SetAssetHandlerURL` and serve an `AssetHandler` there, or `SetBaseURL` when you
serve the files in `resources/` yourself (`debugbar.Resources()` is an `fs.FS`).

Other integrations need three things: create a `DebugBar` per request and describe
the request with `SetRequest`, render or send headers when the response is ready
(`JavascriptRenderer.InjectInHTMLResponse`, `DebugBar.Headers`), and expose
`OpenHandler` and `AssetHandler`, which are both an `http.Handler`.

Frameworks with their own request and response types can reuse the steps of the
middleware instead: `Middleware.ServeInternal` for the internal routes, `Begin` when
a request starts and `Scope.End` with the status, headers and body of the response.

## Collectors

| Collector               | Name           | Shows                                              |
|-------------------------|----------------|----------------------------------------------------|
| `MessagesCollector`     | `messages`     | Log messages with levels and context               |
| `TimeDataCollector`     | `time`         | Request duration and a timeline of measures        |
| `MemoryCollector`       | `memory`       | Peak memory usage                                  |
| `ExceptionsCollector`   | `exceptions`   | Errors, warnings and panics                        |
| `QueryCollector`        | `queries`      | SQL statements with bindings, duration and errors  |
| `TemplateCollector`     | `templates`    | Rendered templates and their data                  |
| `HTTPCollector`         | `http`         | Outgoing HTTP requests                             |
| `RequestDataCollector`  | `request`      | URI, query, headers and cookies                    |
| `ConfigCollector`       | `config`       | Any key/value data                                 |
| `ObjectCountCollector`  | `counter`      | Counts per type                                    |
| `LocalizationCollector` | `localization` | Locale and translation domain                      |
| `GoInfoCollector`       | `go`           | Go version                                         |
| `AggregatedCollector`   | custom         | Merges the data of several collectors              |

`debugbar.Standard()` has the go, messages, request, time, memory and exceptions
collectors; `debugbar.New()` starts empty.

```go
bar := debugbar.Standard()
queries := debugbar.NewQueryCollector("")
if err := bar.AddCollector(queries); err != nil {
	// a collector with that name exists
}
bar.LinkTimeCollector() // show queries and messages on the timeline
bar.SetEditor("vscode") // links to source files

var names []string
err := queries.Trace("select name from users where id = ?", []any{1}, func() (int64, error) {
	names = []string{"alice"} // run the query here
	return int64(len(names)), nil
})

bar.Time().Measure("render", func() { /* ... */ })
bar.Exceptions().AddError(errors.New("oops"))

// Later, anywhere the bar is available
queries, ok := debugbar.Get[*debugbar.QueryCollector](bar, "queries")
```

Values you hand to a collector (messages, context, template data) can be any Go
value: maps, slices, structs with `json` tags, or a `debugbar.Object` when the order
of the keys matters. The keys of a Go map are sorted.

Sensitive keys (`password`, `secret`, `token`, `authorization`, cookies) are masked
in request, config and HTTP data. Add your own with `AddMaskedKeys(...)` on the
collector.

Write your own collector by implementing `DataCollector` (`Name` and `Collect`) and
describe the tab or indicator with the optional `Renderable` interface (`Widgets`).

### Memory usage

Memory figures are the bytes of live and not yet collected heap objects, read from
`runtime/metrics`. The peak is the highest value seen at the moments the debug bar
looks (measures, statements and the end of the request), not a true high-water mark.
The figures are for the whole process, so with concurrent requests they include what
other requests allocate.

## Differences from php-debugbar

- **No global state.** PHP reads the request from superglobals and wraps PDO. Here the
  integration fills the request collector and queries are reported with
  `QueryCollector.Trace` or a `TracedStatement`.
- **Values are plain data.** Variables are converted to JSON and rendered by the JSON
  var dumper in the browser. Symfony's HTML dumper is not ported; a plain text mode
  is available (`VarDumperText`).
- **Assets are embedded** in the binary, so there is nothing to publish.
- **Storage:** memory (new) and files. The Redis, Memcached and PDO storages are not
  ported; implement the `Storage` interface for your own.
- **Datetimes are UTC.**
- Errors carry no stack trace in Go. `ExceptionsCollector` records where `AddError`
  was called and can capture a backtrace at that point. Wrapped errors are shown as
  a chain.
- The frontend still uses the `PhpDebugBar` JavaScript namespace and `phpdebugbar`
  header names, so it stays compatible with upstream assets.

## License

MIT. The frontend and the original design are from
[php-debugbar](https://github.com/php-debugbar/php-debugbar).
