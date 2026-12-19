package httputil

import "net/http"

// Mux is where a server's handlers are mounted: an *http.ServeMux, or one that
// also records the patterns mounted on it.
type Mux interface {
	Handle(pattern string, handler http.Handler)
}

// RecordingMux mounts on ServeMux and records each pattern, in the order
// mounted, so a test can hold every path a server serves to a rule.
type RecordingMux struct {
	*http.ServeMux
	Patterns []string
}

// Handle mounts handler at pattern and records the pattern.
func (m *RecordingMux) Handle(pattern string, handler http.Handler) {
	m.ServeMux.Handle(pattern, handler)
	m.Patterns = append(m.Patterns, pattern)
}
