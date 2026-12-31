// Package errreport centralizes error location and stack capture for structured
// logging and GCP Error Reporting (ADR 030). It is a leaf package: it depends
// only on sloggcp and the runtime, not on domain or storage types.
package errreport

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/zitadel/sloggcp"
)

var (
	enableLocation atomic.Bool
	enableStack    atomic.Bool
	gcpReporting   atomic.Bool
)

// EnableLocation toggles structured report-location capture for newly
// constructed errors when no deeper location exists in the parent chain.
func EnableLocation(enable bool) {
	enableLocation.Store(enable)
}

// EnableStack toggles stack capture for newly constructed errors when no
// deeper stack exists in the parent chain.
func EnableStack(enable bool) {
	enableStack.Store(enable)
}

// GCPReporting toggles GCP Error Reporting log shaping. When enabled,
// per-error LogValue implementations omit location and stack because the GCP
// handler adds them from the ReportLocationError / StackTraceError interfaces.
func GCPReporting(enable bool) {
	gcpReporting.Store(enable)
}

// GCPReportingEnabled reports whether GCP Error Reporting shaping is active.
func GCPReportingEnabled() bool {
	return gcpReporting.Load()
}

// Origin carries structured report location and an optional stack trace.
// Embed it in layer-specific error types and implement sloggcp interfaces via
// the promoted methods.
type Origin struct {
	// This field keeps an error that embeds Origin incomparable, as the stack
	// bytes it once held did. errors.Is compares a comparable error with ==
	// before calling its Is method, which panics on an incomparable Details
	// value and would never match a sentinel with another stack. First, as a
	// zero-size last field would pad the struct.
	_        [0]func()
	location *sloggcp.ReportLocation
	stack    *stack
}

// stack is where an error was raised. Capture records only the call's
// program counters, about a microsecond; the text a log line carries is
// built the first time it is asked for. Most errors never are: a client
// error is logged without its stack, and an error built only to compare
// against with errors.Is is never logged at all.
type stack struct {
	pcs  []uintptr
	once sync.Once
	text []byte
}

// maxStackDepth bounds the frames a stack records.
const maxStackDepth = 64

func (s *stack) bytes() []byte {
	s.once.Do(func() {
		if s.text == nil {
			s.text = formatStack(s.pcs)
		}
	})
	return s.text
}

// formatStack writes pcs in the shape of a Go traceback, the shape
// runtime/debug.Stack prints and error trackers parse: a goroutine header,
// then each frame's function and its file and line. The goroutine number is
// not this goroutine's: reading it would cost what this avoids.
func formatStack(pcs []uintptr) []byte {
	if len(pcs) == 0 {
		return nil
	}
	buf := make([]byte, 0, 128*len(pcs))
	buf = append(buf, "goroutine 1 [running]:\n"...)
	frames := runtime.CallersFrames(pcs)
	for {
		frame, more := frames.Next()
		buf = fmt.Appendf(buf, "%s(...)\n\t%s:%d", frame.Function, frame.File, frame.Line)
		if frame.Entry != 0 && frame.PC >= frame.Entry {
			buf = fmt.Appendf(buf, " +0x%x", frame.PC-frame.Entry)
		}
		buf = append(buf, '\n')
		if !more {
			return buf
		}
	}
}

// stackSource is met by every error that embeds an [Origin], so a wrapping
// error takes over its cause's stack without formatting it.
type stackSource interface {
	originStack() *stack
}

func (o Origin) originStack() *stack {
	return o.stack
}

// ReportLocation implements [sloggcp.ReportLocationError].
func (o Origin) ReportLocation() *sloggcp.ReportLocation {
	return o.location
}

// StackTrace implements [sloggcp.StackTraceError].
func (o Origin) StackTrace() ([]byte, bool) {
	if o.stack == nil {
		return nil, false
	}
	text := o.stack.bytes()
	return text, len(text) > 0
}

// Capture records diagnostic origin metadata for a newly constructed error.
//
// Location and stack follow deepest-first inheritance: when parent already
// implements the sloggcp interfaces anywhere in its unwrap chain, the deepest
// values are reused. Otherwise a fresh location and/or stack is captured when
// the corresponding global toggle is enabled.
//
// callerSkip is the number of frames to skip to reach the logical construction
// call site, matching [runtime.Caller] at that site (for example 2 from
// domain.newError, 1 from domain.Error.WithParent).
func Capture(parent error, callerSkip int) Origin {
	var origin Origin

	if loc := deepestReportLocation(parent); loc != nil {
		origin.location = loc
	} else if enableLocation.Load() {
		origin.location = sloggcp.NewReportLocation(callerSkip + captureFrames)
	}

	if trace := deepestStack(parent); trace != nil {
		origin.stack = trace
	} else if enableStack.Load() {
		pcs := make([]uintptr, maxStackDepth)
		// Skip runtime.Callers and Capture: the text starts at the code that
		// constructed the error.
		origin.stack = &stack{pcs: pcs[:runtime.Callers(2, pcs)]}
	}

	return origin
}

// WithOrigin returns err carrying the origin [Capture] records for it, so an
// error that wraps it inherits that origin instead of its own construction
// site. A function that translates errors for many callers uses it to report
// the caller: callerSkip 1 is the caller of the function calling WithOrigin.
// It returns nil for a nil err.
func WithOrigin(err error, callerSkip int) error {
	if err == nil {
		return nil
	}
	return originError{error: err, Origin: Capture(err, callerSkip)}
}

type originError struct {
	error
	Origin
}

func (e originError) Unwrap() error { return e.error }

const captureFrames = 2 // Capture and NewReportLocation between caller and runtime.Caller.

func deepestReportLocation(err error) *sloggcp.ReportLocation {
	var deepest *sloggcp.ReportLocation
	for err != nil {
		if rle, ok := errors.AsType[sloggcp.ReportLocationError](err); ok {
			if loc := rle.ReportLocation(); loc != nil {
				deepest = loc
			}
		}
		err = errors.Unwrap(err)
	}
	return deepest
}

func deepestStack(err error) *stack {
	var deepest *stack
	for err != nil {
		var src stackSource
		if errors.As(err, &src) && src.originStack() != nil {
			deepest = src.originStack()
		} else if ste, ok := errors.AsType[sloggcp.StackTraceError](err); ok {
			if trace, ok := ste.StackTrace(); ok && len(trace) > 0 {
				deepest = &stack{text: trace}
			}
		}
		err = errors.Unwrap(err)
	}
	return deepest
}
