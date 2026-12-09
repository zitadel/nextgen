package server

import (
	"context"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/errreport"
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

// TestTheLeadServesWhileItsCellCannotStart: a lead whose cell cannot be
// built (its database down) does not exit before the control plane beside
// it starts: it listens, answers 503 while it builds both again, and stops
// when asked.
func TestTheLeadServesWhileItsCellCannotStart(t *testing.T) {
	_, configPath := tempServerConfig(t)
	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	// Nothing migrated this database: neither app can be built.
	cfg.Platform.BootstrapProject = true
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	cfg.Server.Address = ln.Addr().String()
	require.NoError(t, ln.Close())
	// run installs its logger as the default, and its error reporting.
	previous, previousOutput, previousFlags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(previousOutput)
		log.SetFlags(previousFlags)
		errreport.EnableLocation(false)
		errreport.EnableStack(false)
	})

	prev := besideWait
	besideWait = 10 * time.Millisecond
	t.Cleanup(func() { besideWait = prev })

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	cp := cfg
	go func() { done <- run(ctx, cfg, nil, phases{serve: true, platform: &cp}) }()

	var resp *http.Response
	require.Eventually(t, func() bool {
		resp, err = http.Get("http://" + cfg.Server.Address + "/api/v1/projects/proj_1/users")
		return err == nil
	}, 10*time.Second, 50*time.Millisecond, "the lead stopped: %v", err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)
	assert.Equal(t, "5", resp.Header.Get("Retry-After"))

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("the lead did not stop")
	}
}

// TestACellRequestWaitsForTheCellToStart: a request for a cell's own project
// that arrives while the cell's app is built is served once it runs; one
// for an app that does not start is answered 503 after the wait.
func TestACellRequestWaitsForTheCellToStart(t *testing.T) {
	prev := besideWait
	besideWait = 10 * time.Millisecond
	t.Cleanup(func() { besideWait = prev })

	b := &beside{ready: make(chan struct{})}
	w := httptest.NewRecorder()
	b.serveCell(w, httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_1/users", nil))
	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
	assert.Equal(t, "5", w.Header().Get("Retry-After"))
	assert.Contains(t, w.Body.String(), `"reason":"cell.starting"`)

	besideWait = 10 * time.Second
	go func() {
		time.Sleep(50 * time.Millisecond)
		b.handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
		close(b.ready)
	}()
	w = httptest.NewRecorder()
	b.serveCell(w, httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_1/users", nil))
	assert.Equal(t, http.StatusTeapot, w.Code)
}

// A starting cell is alive but not ready: its probes answer at once, so an
// orchestrator neither restarts it nor waits on it.
func TestAStartingCellAnswersItsProbesAtOnce(t *testing.T) {
	b := &beside{ready: make(chan struct{})}
	for path, want := range map[string]int{
		"/livez":         http.StatusOK,
		"/api/v1/livez":  http.StatusOK,
		"/readyz":        http.StatusServiceUnavailable,
		"/api/v1/readyz": http.StatusServiceUnavailable,
	} {
		start := time.Now()
		w := httptest.NewRecorder()
		b.serveCell(w, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, want, w.Code, path)
		assert.Less(t, time.Since(start), time.Second, path)
	}
}

// TestACellServesWhileItsDatabaseIsDown: a cell that does not lead and
// cannot build its app (its database down) does not exit: it relays the
// control plane's requests and answers its own projects 503.
func TestACellServesWhileItsDatabaseIsDown(t *testing.T) {
	var relayed atomic.Value
	cp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		relayed.Store(r.URL.Path)
		w.WriteHeader(http.StatusOK)
	}))
	defer cp.Close()
	_, configPath := tempServerConfig(t)
	cfg, err := loadConfig(configPath)
	require.NoError(t, err)
	// Nothing migrated this database: the cell's app cannot be built.
	cfg.Platform.BootstrapProject = true
	cfg.Cell = cell.New(cell.Config{Self: "us1", Secret: []byte("hop-secret"), Base: cp.URL})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	cfg.Server.Address = ln.Addr().String()
	require.NoError(t, ln.Close())
	previous, previousOutput, previousFlags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(previousOutput)
		log.SetFlags(previousFlags)
		errreport.EnableLocation(false)
		errreport.EnableStack(false)
	})
	prev := besideWait
	besideWait = 10 * time.Millisecond
	t.Cleanup(func() { besideWait = prev })

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- run(ctx, cfg, nil, phases{serve: true}) }()

	base := "http://" + cfg.Server.Address
	var resp *http.Response
	require.Eventually(t, func() bool {
		resp, err = http.Get(base + "/api/v1/platform/residencies")
		return err == nil
	}, 10*time.Second, 50*time.Millisecond, "the cell stopped: %v", err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "/cp/api/v1/platform/residencies", relayed.Load())

	resp, err = http.Get(base + "/us1/api/v1/projects/proj_1/users")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusServiceUnavailable, resp.StatusCode)

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(30 * time.Second):
		t.Fatal("the cell did not stop")
	}
}
