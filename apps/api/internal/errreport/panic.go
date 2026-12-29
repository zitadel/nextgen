package errreport

import (
	"fmt"
	"runtime/debug"
)

type panicError struct {
	value any
	stack []byte
}

// NewPanic returns the error for a recovered panic, with the stack where it
// happened. Call it from the deferred function that recovered value.
func NewPanic(value any) error {
	return panicError{value: value, stack: debug.Stack()}
}

func (e panicError) Error() string { return fmt.Sprintf("panic: %v", e.value) }

// StackTrace implements [sloggcp.StackTraceError].
func (e panicError) StackTrace() ([]byte, bool) { return e.stack, true }
