package debugbar

import "context"

type contextKey struct{}

// NewContext returns a copy of ctx that carries the debug bar.
func NewContext(ctx context.Context, bar *DebugBar) context.Context {
	return context.WithValue(ctx, contextKey{}, bar)
}

// FromContext returns the debug bar carried by ctx. The second result is
// false when there is none, for example because the middleware is disabled.
func FromContext(ctx context.Context) (*DebugBar, bool) {
	bar, ok := ctx.Value(contextKey{}).(*DebugBar)
	return bar, ok && bar != nil
}
