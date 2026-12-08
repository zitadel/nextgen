// Package instance describes the process a request runs in, for the spans
// that tell a cold start from a warm one.
//
// A serverless platform starts a process for a request and keeps it for the
// ones after, so the first request of a process waits for everything the
// process does before it listens, and for the platform starting it. That
// request's server span says so: faas.coldstart, and how long after the
// process started each step of its start ended (zitadel.start.<step>_ms), up
// to the request itself (zitadel.start.request_ms). The rest of the wait a
// caller saw before that span began is the platform's. Every server span
// names the process (zitadel.instance.id), so the requests one process
// answered, and how many it answered at once, can be told apart.
package instance

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.39.0"
	"go.opentelemetry.io/otel/trace"
)

// The span attributes of a process's start.
const (
	AttrID = "zitadel.instance.id"
	// AttrStartPrefix and AttrStartSuffix frame a step's attribute,
	// zitadel.start.<step>_ms: milliseconds from the process's start to the
	// step's end.
	AttrStartPrefix = "zitadel.start."
	AttrStartSuffix = "_ms"
	// AttrRequest is the first request's own start, in the same reckoning.
	AttrRequest = AttrStartPrefix + "request" + AttrStartSuffix
)

// The steps of a start the server marks.
const (
	// StepMain is the end of the Go runtime's and the packages' start: main
	// running.
	StepMain = "main"
	// StepListening is the server accepting connections.
	StepListening = "listening"
	// StepControlPlane is the control plane beside the lead's cell ready.
	StepControlPlane = "control_plane"
	// StepPlatformReader is the control plane's read side beside a cell
	// ready.
	StepPlatformReader = "platform_reader"
	// StepWarm is the end of opening the cell's database connections ahead
	// of the requests that use them.
	StepWarm = "warm"
)

var (
	id      = newID()
	started = processStart()

	mu    sync.Mutex
	steps = map[string]time.Duration{}

	claimed atomic.Bool
)

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// ID names this process.
func ID() string { return id }

// Started is when this process started, as the system reports it, or when
// this package started where the system does not say.
func Started() time.Time { return started }

// Mark records that step ended now. A step marked twice keeps its first end.
func Mark(step string) {
	since := time.Since(started)
	mu.Lock()
	defer mu.Unlock()
	if _, ok := steps[step]; !ok {
		steps[step] = since
	}
}

// Annotate puts the process on span, a request's server span, and on the
// first request of the process marks it as the cold start, with the
// request's own start after the process's. It reports whether span is the
// first: its caller then calls Steps once the request is answered. Only the
// first caller of a process gets the start, whether or not its span records.
func Annotate(span trace.Span, requestStart time.Time) (first bool) {
	first = claimed.CompareAndSwap(false, true)
	if !span.IsRecording() {
		return first
	}
	span.SetAttributes(attribute.String(AttrID, id))
	if first {
		span.SetAttributes(
			semconv.FaaSColdstart(true),
			attribute.Int64(AttrRequest, requestStart.Sub(started).Milliseconds()),
		)
	}
	return first
}

// Steps puts every step marked by now on span, the first request's server
// span, once that request is answered: a step that ended while the request
// waited for it (the app beside the cell, the connections opened ahead) is
// on it too.
func Steps(span trace.Span) {
	if !span.IsRecording() {
		return
	}
	mu.Lock()
	attrs := make([]attribute.KeyValue, 0, len(steps))
	for step, d := range steps {
		attrs = append(attrs, attribute.Int64(AttrStartPrefix+step+AttrStartSuffix, d.Milliseconds()))
	}
	mu.Unlock()
	span.SetAttributes(attrs...)
}
