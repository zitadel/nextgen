package errreport_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/sloggcp"
)

type stubReportLocation struct {
	loc *sloggcp.ReportLocation
}

func (e stubReportLocation) Error() string { return "stub location" }

func (e stubReportLocation) ReportLocation() *sloggcp.ReportLocation { return e.loc }

type stubStackTrace struct {
	trace []byte
}

func (e stubStackTrace) Error() string { return "stub stack" }

func (e stubStackTrace) StackTrace() ([]byte, bool) { return e.trace, true }

type stubChained struct {
	stubReportLocation
	stubStackTrace
}

func (e stubChained) Error() string { return "stub chained" }

func TestCapture_inheritsDeepestParentMetadata(t *testing.T) {
	deepLoc := &sloggcp.ReportLocation{
		FilePath:     "/deep/file.go",
		LineNumber:   42,
		FunctionName: "deep.Func",
	}
	deepStack := []byte("deepest-stack")

	parent := stubChained{
		loc:   deepLoc,
		trace: deepStack,
	}

	errreport.EnableLocation(false)
	errreport.EnableStack(false)
	t.Cleanup(func() {
		errreport.EnableLocation(true)
		errreport.EnableStack(true)
	})

	origin := errreport.Capture(parent, 0)

	assert.Same(t, deepLoc, origin.ReportLocation())
	trace, ok := origin.StackTrace()
	require.True(t, ok)
	assert.Equal(t, deepStack, trace)
}

func TestCapture_freshWhenEnabledAndParentBare(t *testing.T) {
	errreport.EnableLocation(true)
	errreport.EnableStack(true)
	t.Cleanup(func() {
		errreport.EnableLocation(true)
		errreport.EnableStack(true)
	})

	origin := errreport.Capture(errors.New("bare"), 0)

	require.NotNil(t, origin.ReportLocation())
	assert.NotEmpty(t, origin.ReportLocation().FilePath)
	trace, ok := origin.StackTrace()
	require.True(t, ok)
	assert.NotEmpty(t, trace)
}

func TestCapture_skipsFreshWhenDisabled(t *testing.T) {
	errreport.EnableLocation(false)
	errreport.EnableStack(false)
	t.Cleanup(func() {
		errreport.EnableLocation(true)
		errreport.EnableStack(true)
	})

	origin := errreport.Capture(errors.New("bare"), 0)

	assert.Nil(t, origin.ReportLocation())
	_, ok := origin.StackTrace()
	assert.False(t, ok)
}

func TestCapture_deepestLocationInUnwrapChain(t *testing.T) {
	shallow := &sloggcp.ReportLocation{FilePath: "/shallow.go", LineNumber: 1}
	deep := &sloggcp.ReportLocation{FilePath: "/deep.go", LineNumber: 2}

	chain := locationChain{
		loc:   shallow,
		cause: stubReportLocation{loc: deep},
	}

	errreport.EnableLocation(false)
	t.Cleanup(func() { errreport.EnableLocation(true) })

	origin := errreport.Capture(chain, 0)
	assert.Same(t, deep, origin.ReportLocation())
}

type locationChain struct {
	loc   *sloggcp.ReportLocation
	cause error
}

func (c locationChain) Error() string { return "chain" }

func (c locationChain) Unwrap() error { return c.cause }

func (c locationChain) ReportLocation() *sloggcp.ReportLocation { return c.loc }

// originError embeds an Origin the way domain and storage errors do.
type originError struct {
	errreport.Origin
	parent error
}

func (e originError) Error() string { return "origin" }
func (e originError) Unwrap() error { return e.parent }

func raise(parent error) originError {
	return originError{Origin: errreport.Capture(parent, 1), parent: parent}
}

// A captured stack reads like a Go traceback that starts at the code that
// raised the error, so error trackers group it and link its frames.
func TestCapture_stackIsATraceback(t *testing.T) {
	errreport.EnableStack(true)

	trace, ok := raise(nil).StackTrace()

	require.True(t, ok)
	text := string(trace)
	assert.Regexp(t, `^goroutine \d+ \[running\]:\n`, text)
	assert.Contains(t, text, "errreport_test.raise(...)\n\t")
	assert.Regexp(t, `\n\t\S+/errreport_test\.go:\d+`, text)
	assert.NotContains(t, text, "runtime.Callers", "the capture's own frames are skipped")
}

// Wrapping an error keeps the stack of where the cause was raised, and asks
// for no text until a line is written.
func TestCapture_wrapperKeepsCauseStack(t *testing.T) {
	errreport.EnableStack(true)
	cause := raise(nil)

	wrapped := raise(cause)

	causeTrace, _ := cause.StackTrace()
	wrappedTrace, ok := wrapped.StackTrace()
	require.True(t, ok)
	assert.Equal(t, causeTrace, wrappedTrace)
}

// An error carrying an Origin stays incomparable, so errors.Is calls its Is
// method instead of comparing with ==, which panics when another field, such
// as a domain error's Details, holds a map.
func TestOrigin_isIncomparable(t *testing.T) {
	assert.False(t, reflect.TypeFor[errreport.Origin]().Comparable())
}

func BenchmarkCapture(b *testing.B) {
	errreport.EnableStack(true)
	b.ReportAllocs()
	for b.Loop() {
		_ = raise(nil)
	}
}

// A cause that reports an empty stack gives the error none, rather than a
// traceback without frames.
func TestCapture_emptyParentStackIsNone(t *testing.T) {
	errreport.EnableStack(false)
	t.Cleanup(func() { errreport.EnableStack(true) })

	_, ok := errreport.Capture(stubStackTrace{}, 0).StackTrace()

	assert.False(t, ok)
}

// The location is the call site callerSkip names, as runtime.Caller counts it:
// one frame too many would blame the caller's caller.
func TestCapture_locatesTheCallSite(t *testing.T) {
	errreport.EnableLocation(true)

	loc := raise(nil).ReportLocation() // raise skips itself

	require.NotNil(t, loc)
	assert.Contains(t, loc.FunctionName, "TestCapture_locatesTheCallSite")
}
