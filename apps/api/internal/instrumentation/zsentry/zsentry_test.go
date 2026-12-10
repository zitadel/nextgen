package zsentry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
)

type recordingTransport struct {
	mu     sync.Mutex
	events []*sentry.Event
}

func (t *recordingTransport) Flush(time.Duration) bool              { return true }
func (t *recordingTransport) FlushWithContext(context.Context) bool { return true }
func (t *recordingTransport) Configure(sentry.ClientOptions)        {}
func (t *recordingTransport) Close()                                {}
func (t *recordingTransport) SendEvent(event *sentry.Event) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.events = append(t.events, event)
}

func newRecorded(t *testing.T, replace AttributeReplacer) (*Reporter, *recordingTransport) {
	t.Helper()
	recorder := &recordingTransport{}
	transport = recorder
	t.Cleanup(func() { transport = nil })
	reporter, err := New(Config{DSN: "https://key@o1.ingest.example.com/2", Environment: "preview"}, "0123456789ab", "zitadel.server", replace)
	require.NoError(t, err)
	require.NotNil(t, reporter)
	return reporter, recorder
}

func TestNewWithoutDSNReportsNothing(t *testing.T) {
	reporter, err := New(Config{}, "v1", "zitadel.server", nil)
	require.NoError(t, err)
	assert.Nil(t, reporter)
	assert.NoError(t, reporter.Flush(t.Context()))
	assert.NoError(t, reporter.Shutdown(t.Context()))
}

func TestHandlerReportsErrorLinesOnly(t *testing.T) {
	reporter, recorder := newRecorded(t, nil)
	logger := slog.New(reporter.Handler())

	logger.Info("served")
	logger.Warn("client left", "error", errors.New("context canceled"))
	assert.Empty(t, recorder.events)

	logger.Error("run error", "err", errors.New("boom"))
	require.Len(t, recorder.events, 1)
	event := recorder.events[0]
	assert.Equal(t, sentry.LevelError, event.Level)
	assert.Equal(t, "run error", event.Message)
	assert.Equal(t, "preview", event.Environment)
	assert.Equal(t, "0123456789ab", event.Release)
	assert.Equal(t, "zitadel.server", event.ServerName, "no event names the host")
	require.Len(t, event.Exception, 1)
	assert.Equal(t, "*errors.errorString", event.Exception[0].Type)
	assert.Equal(t, "boom", event.Exception[0].Value)
	assert.Empty(t, event.User, "no user")
	assert.Nil(t, event.Request, "no request")
}

func TestHandlerReportsTheCauseChainWithItsStackAndTrace(t *testing.T) {
	errreport.EnableStack(true)
	t.Cleanup(func() { errreport.EnableStack(false) })
	reporter, recorder := newRecorded(t, func(_ []string, attr slog.Attr) slog.Attr {
		if attr.Key == "secret" {
			attr.Value = slog.StringValue("***")
		}
		return attr
	})

	cause := errors.New("connection refused")
	err := domain.ErrInternal(fmt.Errorf("query projects: %w", cause))
	span := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID:    trace.TraceID{1, 2, 3},
		SpanID:     trace.SpanID{4, 5, 6},
		TraceFlags: trace.FlagsSampled,
	})
	ctx := trace.ContextWithSpanContext(t.Context(), span)

	logger := slog.New(reporter.Handler()).With("request_id", "req_1").WithGroup("request")
	logger.ErrorContext(ctx, "api error", slog.Any("error", err), slog.String("secret", "s3cr3t"), slog.String("method", "GET"))

	require.Len(t, recorder.events, 1)
	event := recorder.events[0]

	require.Len(t, event.Exception, 3, "root cause first, the reported error last")
	assert.Equal(t, "connection refused", event.Exception[0].Value)
	assert.Equal(t, "*fmt.wrapError", event.Exception[1].Type)
	main := event.Exception[2]
	assert.Equal(t, err.Code, main.Type)
	assert.Equal(t, err.Code, event.Tags["error.code"])
	require.NotNil(t, main.Mechanism)
	assert.Equal(t, "slog", main.Mechanism.Type)
	require.NotNil(t, main.Stacktrace, "the stack the error was raised with")
	frames := main.Stacktrace.Frames
	require.NotEmpty(t, frames)
	raised := frames[len(frames)-1]
	assert.Equal(t, "TestHandlerReportsTheCauseChainWithItsStackAndTrace", raised.Function,
		"the innermost frame raised the error; the constructors it called are dropped")
	assert.True(t, raised.InApp)
	assert.Positive(t, raised.Lineno)

	assert.Equal(t, sentry.Context{"trace_id": span.TraceID().String(), "span_id": span.SpanID().String()}, event.Contexts["trace"])
	assert.Equal(t, "req_1", event.Tags["request_id"])
	attrs := event.Contexts["log"]
	assert.Equal(t, "***", attrs["request.secret"], "masked as the log handlers mask it")
	assert.Equal(t, "GET", attrs["request.method"])
	assert.NotContains(t, attrs, "request.error", "the error is the exception, not an attribute")
}

func TestHandlerReportsAPanicAsUnhandled(t *testing.T) {
	reporter, recorder := newRecorded(t, nil)
	var stack []byte
	func() {
		defer func() {
			_ = recover()
			stack = debug.Stack()
		}()
		raise()
	}()
	err := panicked{stack: stack}

	slog.New(reporter.Handler()).Error("api error", "error", err)

	require.Len(t, recorder.events, 1)
	main := recorder.events[0].Exception[0]
	require.NotNil(t, main.Mechanism)
	assert.Equal(t, "panic", main.Mechanism.Type)
	assert.False(t, *main.Mechanism.Handled)
	frames := main.Stacktrace.Frames
	require.NotEmpty(t, frames)
	assert.Equal(t, "raise", frames[len(frames)-1].Function, "the stack starts where the panic was raised")
}

type panicked struct{ stack []byte }

func (p panicked) Error() string              { return "panic: nil map" }
func (p panicked) StackTrace() ([]byte, bool) { return p.stack, true }

//go:noinline
func raise() {
	var m map[string]int
	m["x"] = 1
}

func TestFramesParsesAGoTraceback(t *testing.T) {
	traceback := strings.Join([]string{
		"goroutine 1 [running]:",
		"github.com/zitadel/nextgen/internal/service.(*Projects).Get(...)",
		"\t/src/apps/api/internal/service/projects.go:42 +0x1f",
		"github.com/zitadel/nextgen/internal/api.handler(0xc000123456)",
		"\t/src/apps/api/internal/api/handler.go:7 +0x2a",
		"created by net/http.(*Server).Serve in goroutine 1",
		"\t/usr/local/go/src/net/http/server.go:3000 +0x4ab",
		"",
	}, "\n")

	frames := Frames([]byte(traceback))

	require.Len(t, frames, 3)
	assert.Equal(t, "net/http", frames[0].Module)
	assert.Equal(t, "handler", frames[1].Function)
	assert.Equal(t, "github.com/zitadel/nextgen/internal/service", frames[2].Module)
	assert.Equal(t, "(*Projects).Get", frames[2].Function)
	assert.Equal(t, "/src/apps/api/internal/service/projects.go", frames[2].AbsPath)
	assert.Equal(t, 42, frames[2].Lineno)
	assert.Empty(t, Frames(nil))
}
