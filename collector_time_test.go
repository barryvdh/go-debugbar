package debugbar

import (
	"strings"
	"testing"
	"time"
)

func TestStartStopMeasure(t *testing.T) {
	c := NewTimeDataCollector()
	c.StartMeasure("foo", "bar")
	if !c.HasStartedMeasure("foo") {
		t.Fatal("not started")
	}
	if err := c.StopMeasureWith("foo", map[string]any{"bar": "baz"}); err != nil {
		t.Fatal(err)
	}
	if c.HasStartedMeasure("foo") {
		t.Fatal("not stopped")
	}
	m := c.Measures()
	if len(m) != 1 {
		t.Fatal(len(m))
	}
	eq(t, m[0].Get("label"), "bar")
	eqJSON(t, m[0].Get("params"), `{"bar": "baz"}`)
	if num(t, m[0].Get("start")) > num(t, m[0].Get("end")) {
		t.Fatal("start after end")
	}
	if got := strings.Join(m[0].Keys(), ","); got != "label,start,relative_start,end,relative_end,duration,duration_str,memory,memory_str,params,params_html,collector,group" {
		t.Fatal(got)
	}
	eq(t, m[0].Get("collector"), nil)
}

func TestStoppingUnknownMeasureFails(t *testing.T) {
	err := NewTimeDataCollector().StopMeasure("nope")
	if err == nil || err.Error() != "Failed stopping measure 'nope' because it hasn't been started" {
		t.Fatal(err)
	}
}

func TestMeasureClosure(t *testing.T) {
	c := NewTimeDataCollector()
	called := false
	c.Measure("bar", func() { called = true })
	if !called {
		t.Fatal("not called")
	}
	eq(t, c.Measures()[0].Get("label"), "bar")
}

func TestCollectStopsRunningMeasuresAndSorts(t *testing.T) {
	start := time.Now()
	c := NewTimeDataCollector()
	c.SetRequestStartTime(start)
	c.AddMeasure("late", start.Add(2*time.Second), start.Add(3*time.Second), nil, "", "")
	c.AddMeasure("early", start.Add(time.Second), start.Add(1500*time.Millisecond), nil, "db", "Db")
	c.StartMeasure("running", "")
	data := collect(c)
	eq(t, Dig(data, "count"), 3)
	eq(t, Dig(data, "start"), unixSeconds(start))
	if num(t, Dig(data, "duration")) < 0 {
		t.Fatal("negative duration")
	}
	var labels []string
	for _, m := range array(t, Dig(data, "measures")) {
		labels = append(labels, str(t, Dig(m, "label")))
	}
	if got := strings.Join(labels, ","); got != "running,early,late" {
		t.Fatal(got)
	}
	eq(t, Dig(data, "measures", 1, "duration_str"), "500ms")
	eq(t, Dig(data, "measures", 1, "collector"), "db")
	eq(t, Dig(data, "measures", 1, "group"), "Db")
	eq(t, Dig(data, "measures", 1, "relative_start"), 1.0)
	eq(t, Dig(data, "end"), unixSeconds(c.RequestEndTime()))
	if c.RequestStartTime() != start || c.RequestDuration() <= 0 {
		t.Fatal("request times")
	}
}

func TestMergesRepeatedMeasures(t *testing.T) {
	start := time.Now()
	c := NewTimeDataCollector()
	c.SetRequestStartTime(start)
	c.MergeRepeatedMeasures()
	c.AddMeasure("q", start, start.Add(time.Second), nil, "", "")
	c.AddMeasure("q", start.Add(2*time.Second), start.Add(4*time.Second), nil, "", "")
	c.AddMeasure("other", start, start, nil, "", "")
	m := c.Measures()
	if len(m) != 2 {
		t.Fatal(len(m))
	}
	eq(t, m[0].Get("duration"), 3.0)
	eq(t, m[0].Get("duration_str"), "3s")
	eq(t, m[0].Get("end"), unixSeconds(start.Add(4*time.Second)))
	eqJSON(t, m[0].Get("values"), `[{"relative_start": 0, "duration": 1}, {"relative_start": 2, "duration": 2}]`)
	if m[1].Has("values") {
		t.Fatal("unexpected values")
	}
}

func TestMeasuresMemory(t *testing.T) {
	c := NewTimeDataCollector()
	c.ShowMemoryUsage()
	c.StartMeasure("alloc", "")
	if err := c.StopMeasure("alloc"); err != nil {
		t.Fatal(err)
	}
	m := c.Measures()[0]
	if _, ok := toInt(m.Get("memory")); !ok {
		t.Fatal("memory is not a number")
	}
	if !strings.HasSuffix(str(t, m.Get("memory_str")), "B") {
		t.Fatal(m.Get("memory_str"))
	}
}

func TestTimeResetClearsMeasures(t *testing.T) {
	c := NewTimeDataCollector()
	c.AddMeasure("a", time.Time{}, time.Time{}, nil, "", "")
	c.StartMeasure("b", "")
	c.Reset()
	if len(c.Measures()) != 0 || c.HasStartedMeasure("b") {
		t.Fatal("not reset")
	}
	if !c.RequestEndTime().IsZero() {
		t.Fatal("request end not reset")
	}
}
