package debugbar

import (
	"strings"
	"sync"
)

// Header is an HTTP header.
type Header struct {
	Name  string
	Value string
}

// HTTPDriver is an abstraction over the response headers and session of the
// host framework.
//
// The session is only needed to stack data across redirects, see
// [DebugBar.StackData].
type HTTPDriver interface {
	// SetHeaders sets HTTP headers on the response.
	SetHeaders(headers []Header)
	// IsSessionStarted reports whether the session is started.
	IsSessionStarted() bool
	SetSessionValue(name string, value any)
	HasSessionValue(name string) bool
	// SessionValue returns a session value and whether it exists.
	SessionValue(name string) (any, bool)
	DeleteSessionValue(name string)
}

// MemoryHTTPDriver is an [HTTPDriver] that keeps headers and session values
// in memory.
//
// Framework integrations read the headers back after the request and persist
// the session wherever suits them; it is also handy in tests.
type MemoryHTTPDriver struct {
	mu             sync.Mutex
	headers        []Header
	session        map[string]any
	sessionStarted bool
}

// NewMemoryHTTPDriver creates a driver without a session.
func NewMemoryHTTPDriver() *MemoryHTTPDriver {
	return &MemoryHTTPDriver{session: map[string]any{}}
}

// NewMemoryHTTPDriverWithSession creates a driver with a started session
// holding the given values, which may be nil.
func NewMemoryHTTPDriverWithSession(values map[string]any) *MemoryHTTPDriver {
	session := make(map[string]any, len(values))
	for name, value := range values {
		session[name] = value
	}
	return &MemoryHTTPDriver{session: session, sessionStarted: true}
}

// Headers returns the headers set so far.
func (d *MemoryHTTPDriver) Headers() []Header {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]Header(nil), d.headers...)
}

// TakeHeaders removes and returns the headers set so far.
func (d *MemoryHTTPDriver) TakeHeaders() []Header {
	d.mu.Lock()
	defer d.mu.Unlock()
	headers := d.headers
	d.headers = nil
	return headers
}

// Session returns a copy of the session values.
func (d *MemoryHTTPDriver) Session() map[string]any {
	d.mu.Lock()
	defer d.mu.Unlock()
	session := make(map[string]any, len(d.session))
	for name, value := range d.session {
		session[name] = value
	}
	return session
}

// SetHeaders implements [HTTPDriver]. A header replaces an earlier one with
// the same name.
func (d *MemoryHTTPDriver) SetHeaders(headers []Header) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, header := range headers {
		kept := d.headers[:0]
		for _, existing := range d.headers {
			if !strings.EqualFold(existing.Name, header.Name) {
				kept = append(kept, existing)
			}
		}
		d.headers = append(kept, header)
	}
}

// IsSessionStarted implements [HTTPDriver].
func (d *MemoryHTTPDriver) IsSessionStarted() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.sessionStarted
}

// SetSessionValue implements [HTTPDriver].
func (d *MemoryHTTPDriver) SetSessionValue(name string, value any) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.session[name] = value
}

// HasSessionValue implements [HTTPDriver].
func (d *MemoryHTTPDriver) HasSessionValue(name string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, ok := d.session[name]
	return ok
}

// SessionValue implements [HTTPDriver].
func (d *MemoryHTTPDriver) SessionValue(name string) (any, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	value, ok := d.session[name]
	return value, ok
}

// DeleteSessionValue implements [HTTPDriver].
func (d *MemoryHTTPDriver) DeleteSessionValue(name string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.session, name)
}
