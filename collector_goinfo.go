package debugbar

import "runtime"

// GoInfoCollector collects info about the Go runtime the application runs on.
type GoInfoCollector struct{}

// NewGoInfoCollector creates a Go info collector.
func NewGoInfoCollector() *GoInfoCollector {
	return &GoInfoCollector{}
}

// Name implements [DataCollector].
func (*GoInfoCollector) Name() string {
	return "go"
}

// Collect implements [DataCollector].
func (*GoInfoCollector) Collect() any {
	return Object{
		{Key: "version", Value: runtime.Version()},
		{Key: "compiler", Value: runtime.Compiler},
		{Key: "os", Value: runtime.GOOS},
		{Key: "arch", Value: runtime.GOARCH},
	}
}

// Widgets implements [Renderable].
func (*GoInfoCollector) Widgets() []Widget {
	return []Widget{{Name: "go_version", Options: Object{
		{Key: "icon", Value: "code"},
		{Key: "tooltip", Value: "Go Version"},
		{Key: "map", Value: "go.version"},
		{Key: "default", Value: ""},
	}}}
}
