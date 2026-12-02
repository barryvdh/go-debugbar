package debugbar

import (
	"runtime"
	"strconv"
	"sync"
	"time"
)

// TracedStatement is a statement that was executed against a database.
//
// Build one with [NewTracedStatement], finish it with End or Fail and hand
// it to [QueryCollector.AddStatement]. A statement must not be changed after
// it was added.
type TracedStatement struct {
	sql          string
	queryType    string
	params       []any
	namedParams  Object
	rowCount     int64
	startTime    time.Time
	endTime      time.Time
	startMemory  int64
	endMemory    int64
	failed       bool
	errorCode    string
	errorMessage string
	source       *Source
	connection   string
}

// NewTracedStatement creates a statement and starts timing it. The location
// of the caller is recorded as its source.
func NewTracedStatement(sql string) *TracedStatement {
	start := time.Now()
	memory := CurrentMemoryUsage()
	s := &TracedStatement{
		sql:         sql,
		startTime:   start,
		endTime:     start,
		startMemory: memory,
		endMemory:   memory,
	}
	if _, file, line, ok := runtime.Caller(1); ok {
		s.source = &Source{File: file, Line: line}
	}
	return s
}

// WithParams sets the positional bindings ("?" or "$1").
func (s *TracedStatement) WithParams(params ...any) *TracedStatement {
	s.params = params
	return s
}

// WithNamedParams sets the named bindings (":name"), given as a map or an
// [Object].
func (s *TracedStatement) WithNamedParams(params any) *TracedStatement {
	s.namedParams = toObject(params)
	return s
}

// WithType sets a label for the kind of query, e.g. "transaction" or
// "explain".
func (s *TracedStatement) WithType(queryType string) *TracedStatement {
	s.queryType = queryType
	return s
}

// OnConnection sets the name of the connection the statement ran on.
func (s *TracedStatement) OnConnection(connection string) *TracedStatement {
	s.connection = connection
	return s
}

// WithSource overrides where the statement was issued from. Pass nil when
// the source is unknown.
func (s *TracedStatement) WithSource(source *Source) *TracedStatement {
	if source != nil {
		clone := *source
		source = &clone
	}
	s.source = source
	return s
}

// WithLocation sets the file and line the statement was issued from.
func (s *TracedStatement) WithLocation(file string, line int) *TracedStatement {
	s.source = &Source{File: file, Line: line}
	return s
}

// WithTimes sets explicit start and end times.
func (s *TracedStatement) WithTimes(start, end time.Time) *TracedStatement {
	s.startTime, s.endTime = start, end
	return s
}

// End marks the statement as finished successfully, now.
func (s *TracedStatement) End(rowCount int64) *TracedStatement {
	s.endTime = time.Now()
	s.endMemory = CurrentMemoryUsage()
	s.rowCount = rowCount
	return s
}

// Fail marks the statement as failed, now.
func (s *TracedStatement) Fail(code, message string) *TracedStatement {
	s.endTime = time.Now()
	s.endMemory = CurrentMemoryUsage()
	s.failed = true
	s.errorCode, s.errorMessage = code, message
	return s
}

// SQL returns the statement as it was given, with placeholders.
func (s *TracedStatement) SQL() string {
	return s.sql
}

// Duration returns how long the statement took.
func (s *TracedStatement) Duration() time.Duration {
	return s.endTime.Sub(s.startTime)
}

// IsSuccess reports whether the statement did not fail.
func (s *TracedStatement) IsSuccess() bool {
	return !s.failed
}

// MemoryUsage returns the change in memory usage while the statement ran.
func (s *TracedStatement) MemoryUsage() int64 {
	return s.endMemory - s.startMemory
}

// QueryCollector collects database queries.
//
// There is no universal database interface to hook into, so statements are
// reported by the application or a database integration, either with
// [QueryCollector.Trace] or by building a [TracedStatement].
type QueryCollector struct {
	CollectorBase
	name      string
	formatter QueryFormatter

	mu                  sync.Mutex
	statements          []*TracedStatement
	renderSQLWithParams bool
	durationBackground  bool
	slowThreshold       time.Duration
	hasSlowThreshold    bool
}

// NewQueryCollector creates a query collector. An empty name selects the
// default, "queries".
func NewQueryCollector(name string) *QueryCollector {
	if name == "" {
		name = "queries"
	}
	return &QueryCollector{name: name, renderSQLWithParams: true, durationBackground: true}
}

// SetRenderSQLWithParams sets whether bindings are rendered into the SQL
// shown in the bar. It is on by default.
func (c *QueryCollector) SetRenderSQLWithParams(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.renderSQLWithParams = enabled
}

// SetDurationBackground sets whether the relative duration is shown as a
// background bar. It is on by default.
func (c *QueryCollector) SetDurationBackground(enabled bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.durationBackground = enabled
}

// SetSlowThreshold highlights statements that take at least this long.
func (c *QueryCollector) SetSlowThreshold(threshold time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.slowThreshold, c.hasSlowThreshold = threshold, true
}

// AddStatement adds a finished statement.
func (c *QueryCollector) AddStatement(statement *TracedStatement) {
	if statement == nil {
		return
	}
	group := c.name
	if statement.connection != "" && statement.connection != "default" {
		group += " " + statement.connection
	}
	c.addTimeMeasure(c.name, statement.sql, statement.startTime, statement.endTime, group)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.statements = append(c.statements, statement)
}

// Trace runs and records a statement. run returns the number of affected or
// returned rows; its error marks the statement as failed and is returned.
//
//	err := queries.Trace("select name from users where id = ?", []any{1}, func() (int64, error) {
//		rows, err := db.Query(...)
//		...
//		return count, err
//	})
func (c *QueryCollector) Trace(sql string, params []any, run func() (rowCount int64, err error)) error {
	statement := NewTracedStatement(sql).WithParams(params...)
	if _, file, line, ok := runtime.Caller(1); ok {
		statement.WithLocation(file, line)
	}
	rowCount, err := run()
	if err != nil {
		statement.Fail("0", err.Error())
	} else {
		statement.End(rowCount)
	}
	c.AddStatement(statement)
	return err
}

// Statements returns the recorded statements.
func (c *QueryCollector) Statements() []*TracedStatement {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]*TracedStatement(nil), c.statements...)
}

// Name implements [DataCollector].
func (c *QueryCollector) Name() string {
	return c.name
}

// Collect implements [DataCollector].
func (c *QueryCollector) Collect() any {
	links := c.EditorLinks()
	c.mu.Lock()
	defer c.mu.Unlock()

	var total float64
	var memory, peak int64
	failed := 0
	for _, stmt := range c.statements {
		total += stmt.Duration().Seconds()
		memory += stmt.MemoryUsage()
		peak = max(peak, stmt.endMemory)
		if stmt.failed {
			failed++
		}
	}

	startPercent := 0.0
	statements := make([]Object, len(c.statements))
	for i, stmt := range c.statements {
		var sql string
		switch {
		case !c.renderSQLWithParams:
			sql = c.formatter.FormatSQL(stmt.sql)
		case len(stmt.namedParams) > 0:
			sql = c.formatter.FormatSQLWithNamedBindings(stmt.sql, stmt.namedParams)
		default:
			sql = c.formatter.FormatSQLWithBindings(stmt.sql, stmt.params)
		}
		params := stmt.namedParams
		if len(params) == 0 {
			params = make(Object, len(stmt.params))
			for j, p := range stmt.params {
				params[j] = Member{Key: strconv.Itoa(j), Value: p}
			}
		}
		duration := stmt.Duration().Seconds()
		errorCode := "0"
		if stmt.failed {
			errorCode = stmt.errorCode
		}
		var filename, link any
		if stmt.source != nil {
			filename = c.formatter.FormatSource(stmt.source, true)
			if stmt.source.File != "" {
				link = links.linkValue(stmt.source.File, stmt.source.Line)
			}
		}
		connection := stmt.connection
		if connection == "" {
			connection = "default"
		}
		out := Object{
			{Key: "sql", Value: sql},
			{Key: "type", Value: stmt.queryType},
			{Key: "row_count", Value: stmt.rowCount},
			{Key: "params", Value: params},
			{Key: "duration", Value: duration},
			{Key: "duration_str", Value: FormatDuration(duration)},
			{Key: "memory", Value: stmt.MemoryUsage()},
			{Key: "memory_str", Value: FormatBytes(stmt.MemoryUsage(), 2)},
			{Key: "end_memory", Value: stmt.endMemory},
			{Key: "end_memory_str", Value: FormatBytes(stmt.endMemory, 2)},
			{Key: "is_success", Value: !stmt.failed},
			{Key: "error_code", Value: errorCode},
			{Key: "error_message", Value: stmt.errorMessage},
			{Key: "backtrace", Value: nil},
			{Key: "filename", Value: filename},
			{Key: "xdebug_link", Value: link},
			{Key: "slow", Value: c.hasSlowThreshold && c.slowThreshold <= stmt.Duration()},
			{Key: "connection", Value: connection},
		}
		if c.durationBackground && total > 0 {
			widthPercent := duration / total * 100
			out.Set("start_percent", roundTo(startPercent, 3))
			out.Set("width_percent", roundTo(widthPercent, 3))
			startPercent += widthPercent
		}
		statements[i] = out
	}

	return Object{
		{Key: "nb_statements", Value: len(statements)},
		{Key: "nb_failed_statements", Value: failed},
		{Key: "accumulated_duration", Value: total},
		{Key: "accumulated_duration_str", Value: FormatDuration(total)},
		{Key: "memory_usage", Value: memory},
		{Key: "memory_usage_str", Value: FormatBytes(memory, 2)},
		{Key: "peak_memory_usage", Value: peak},
		{Key: "peak_memory_usage_str", Value: FormatBytes(peak, 2)},
		{Key: "statements", Value: statements},
	}
}

// Widgets implements [Renderable].
func (c *QueryCollector) Widgets() []Widget {
	return []Widget{
		{Name: "database", Options: Object{
			{Key: "icon", Value: "database"},
			{Key: "widget", Value: "PhpDebugBar.Widgets.SQLQueriesWidget"},
			{Key: "map", Value: c.name},
			{Key: "default", Value: "[]"},
		}},
		{Name: "database:badge", Options: Object{
			{Key: "map", Value: c.name + ".nb_statements"},
			{Key: "default", Value: 0},
		}},
	}
}

// Assets implements [AssetProvider].
func (c *QueryCollector) Assets() *Assets {
	return &Assets{
		CSS: []string{"widgets/sqlqueries/widget.css"},
		JS:  []string{"widgets/sqlqueries/widget.js"},
	}
}

// Reset implements [Resettable].
func (c *QueryCollector) Reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.statements = nil
}
