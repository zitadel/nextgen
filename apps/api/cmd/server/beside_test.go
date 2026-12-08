package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
)

type cellOnlyKey struct{}

// TestCrossAppKeepsCancellationAndTraceOnly: the control plane beside a cell
// sees the request's span and cancellation, never what the cell's
// middleware stored in the context.
func TestCrossAppKeepsCancellationAndTraceOnly(t *testing.T) {
	sc := trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, TraceFlags: trace.FlagsSampled})
	parent, cancel := context.WithCancel(context.WithValue(trace.ContextWithSpanContext(context.Background(), sc), cellOnlyKey{}, "cell"))
	ctx, done := crossApp(parent)
	defer done()

	assert.Nil(t, ctx.Value(cellOnlyKey{}))
	assert.Equal(t, sc.TraceID(), trace.SpanContextFromContext(ctx).TraceID())
	cancel()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("the parent's cancellation did not cross")
	}
}

// TestTheControlPlaneBesideAnswers503UntilItRuns: a request for a control
// plane that has not started waits, then gets 503; once it runs, it serves.
func TestTheControlPlaneBesideAnswers503UntilItRuns(t *testing.T) {
	prev := besideWait
	besideWait = 10 * time.Millisecond
	t.Cleanup(func() { besideWait = prev })

	b := &beside{ready: make(chan struct{})}
	w := httptest.NewRecorder()
	b.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/cp/api/v1/users/me", nil))
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "5", w.Header().Get("Retry-After"))

	var got *http.Request
	b.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(http.StatusTeapot)
	})
	close(b.ready)
	r := httptest.NewRequest(http.MethodGet, "/cp/api/v1/users/me", nil)
	r = r.WithContext(context.WithValue(r.Context(), cellOnlyKey{}, "cell"))
	w = httptest.NewRecorder()
	b.ServeHTTP(w, r)
	assert.Equal(t, http.StatusTeapot, w.Code)
	require.NotNil(t, got)
	assert.Nil(t, got.Context().Value(cellOnlyKey{}))
}

// TestTheReadSideIsNotWaitedFor: a region's read side that has not started
// answers 503 at once, which the cell takes to the lead; nobody waits for a
// copy while the lead can answer.
func TestTheReadSideIsNotWaitedFor(t *testing.T) {
	b := &beside{ready: make(chan struct{}), reader: true}
	w := httptest.NewRecorder()
	started := time.Now()
	b.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil))
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Less(t, time.Since(started), besideWait/2)

	b.handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	close(b.ready)
	w = httptest.NewRecorder()
	b.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/users/me", nil))
	assert.Equal(t, http.StatusTeapot, w.Code)
}
