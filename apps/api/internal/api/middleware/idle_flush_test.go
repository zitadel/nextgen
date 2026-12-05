package middleware

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serve runs one request through handler and fails the test if its
// response does not end in time.
func serve(t *testing.T, handler http.Handler, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	done := make(chan struct{})
	go func() {
		defer close(done)
		handler.ServeHTTP(rec, req)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the response waited")
	}
	return rec
}

func get(path string) *http.Request { return httptest.NewRequest(http.MethodGet, path, nil) }

// waitFor fails the test unless ch is closed or sends within a few seconds.
func waitFor[T any](t *testing.T, ch <-chan T, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal(what)
	}
}

func TestWithIdleFlushFlushesWhenTheNextRequestStarts(t *testing.T) {
	flushed := make(chan struct{}, 4)
	handler := WithIdleFlush(time.Minute, func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		assert.True(t, ok, "the flush is bounded")
		assert.Greater(t, time.Until(deadline), 30*time.Second, "by the limit")
		flushed <- struct{}{}
		return nil
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := serve(t, handler, get("/"))
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Empty(t, flushed, "the request that leaves the server idle does not flush")

	serve(t, handler, get("/"))
	waitFor(t, flushed, "the next request did not flush what the first left")
}

func TestWithIdleFlushNeverHoldsTheResponse(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	started := make(chan struct{}, 1)
	handler := WithIdleFlush(time.Minute, func(context.Context) error {
		started <- struct{}{}
		<-release
		return nil
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "2")
		_, _ = w.Write([]byte("ok"))
	}))

	serve(t, handler, get("/"))
	rec := serve(t, handler, get("/"))
	waitFor(t, started, "the second request did not start a flush")
	assert.Equal(t, "ok", rec.Body.String(), "the whole body is sent while the export runs")
	// A third request while the export still runs starts no second one.
	serve(t, handler, get("/"))
	assert.Empty(t, started, "one flush at a time")
}

func TestWithIdleFlushSkipsWhileAnotherRequestIsInFlight(t *testing.T) {
	var flushes atomic.Int32
	flushed := make(chan struct{}, 4)
	release := make(chan struct{})
	entered := make(chan struct{})
	handler := WithIdleFlush(time.Minute, func(context.Context) error {
		flushes.Add(1)
		flushed <- struct{}{}
		return nil
	})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/long" {
			close(entered)
			<-release
		}
	}))

	var wg sync.WaitGroup
	wg.Go(func() { handler.ServeHTTP(httptest.NewRecorder(), get("/long")) })
	<-entered

	serve(t, handler, get("/short"))
	serve(t, handler, get("/short"))
	assert.Zero(t, flushes.Load(), "the long request keeps the instance running")

	close(release)
	wg.Wait()
	serve(t, handler, get("/short"))
	waitFor(t, flushed, "the request after the idle server did not flush")
	assert.EqualValues(t, 1, flushes.Load())
}

func TestWithIdleFlushFlushesAfterAPanic(t *testing.T) {
	flushed := make(chan struct{}, 4)
	handler := WithIdleFlush(time.Minute, func(context.Context) error {
		flushed <- struct{}{}
		return nil
	})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panic" {
			panic("boom")
		}
	}))

	require.Panics(t, func() { handler.ServeHTTP(httptest.NewRecorder(), get("/panic")) })
	// The count went back to zero: the next request flushes what it left.
	serve(t, handler, get("/"))
	waitFor(t, flushed, "the request after a panic did not flush")
}

func TestWithIdleFlushOutlivesAClientThatLeft(t *testing.T) {
	flushErr := make(chan error, 1)
	handler := WithIdleFlush(time.Minute, func(ctx context.Context) error {
		flushErr <- ctx.Err()
		return errors.New("logged, not returned")
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	serve(t, handler, get("/"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	serve(t, handler, get("/").WithContext(ctx))

	select {
	case err := <-flushErr:
		assert.NoError(t, err, "a request the client cancelled still flushes")
	case <-time.After(5 * time.Second):
		t.Fatal("no flush")
	}
}

func TestWithIdleFlushOffReturnsNext(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	var called atomic.Bool
	flush := func(context.Context) error { called.Store(true); return nil }

	for _, limit := range []time.Duration{0, -time.Second} {
		handler := WithIdleFlush(limit, flush)(next)
		handler.ServeHTTP(httptest.NewRecorder(), get("/"))
		handler.ServeHTTP(httptest.NewRecorder(), get("/"))
	}
	handler := WithIdleFlush(time.Minute, nil)(next)
	handler.ServeHTTP(httptest.NewRecorder(), get("/"))
	handler.ServeHTTP(httptest.NewRecorder(), get("/"))
	time.Sleep(10 * time.Millisecond)
	assert.False(t, called.Load())
}

// A declared body's last byte waits for what the handler handed over, so the
// response cannot end before the audit write.
func TestWithIdleFlushHoldsADeclaredBodyUntilTheHandedOverWait(t *testing.T) {
	body := bytes.Repeat([]byte("telemetry"), 16<<10)
	waiting := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(WithIdleFlush(time.Minute, func(context.Context) error {
		return nil
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		DeferResponseWait(r.Context(), func() {
			close(waiting)
			<-release
		})
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		// Written in parts large enough to bypass the server's buffers, so
		// without the middleware the client would read it all before the
		// handler returns.
		for part := range slices.Chunk(body, 32<<10) {
			_, _ = w.Write(part)
		}
	})))
	t.Cleanup(server.Close)

	response, err := server.Client().Get(server.URL)
	require.NoError(t, err, "the headers arrive while the wait runs")
	t.Cleanup(func() { _ = response.Body.Close() })

	read := make(chan []byte, 1)
	go func() {
		got, _ := io.ReadAll(response.Body)
		read <- got
	}()
	<-waiting
	select {
	case <-read:
		t.Fatal("the response ended before the handed-over wait finished")
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	select {
	case got := <-read:
		assert.Equal(t, body, got)
	case <-time.After(5 * time.Second):
		t.Fatal("the response did not end after the wait")
	}
}

func TestLastByteWriterPassesOtherBodiesThrough(t *testing.T) {
	t.Run("no declared length", func(t *testing.T) {
		rec := httptest.NewRecorder()
		w := &lastByteWriter{ResponseWriter: rec, remaining: -1}
		n, err := w.Write([]byte("abc"))
		require.NoError(t, err)
		assert.Equal(t, 3, n)
		assert.Equal(t, "abc", rec.Body.String())
	})
	t.Run("declared length", func(t *testing.T) {
		rec := httptest.NewRecorder()
		w := &lastByteWriter{ResponseWriter: rec, remaining: -1}
		w.Header().Set("Content-Length", "5")
		_, _ = w.Write([]byte("ab"))
		n, err := w.Write([]byte("cde"))
		require.NoError(t, err)
		assert.Equal(t, 3, n)
		assert.Equal(t, "abcd", rec.Body.String(), "the last byte waits")
		n, err = w.Write([]byte("f"))
		assert.ErrorIs(t, err, http.ErrContentLength, "the body is complete")
		assert.Zero(t, n)
		w.release()
		assert.Equal(t, "abcde", rec.Body.String())
	})
}

// The response ends only once the waits a handler handed over are done, and
// never waits for the telemetry flush.
func TestWithIdleFlushRunsHandedOverWaits(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	var waited atomic.Bool
	handler := WithIdleFlush(time.Minute, func(context.Context) error {
		<-release
		return nil
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handed := DeferResponseWait(r.Context(), func() {
			time.Sleep(20 * time.Millisecond)
			waited.Store(true)
		})
		assert.True(t, handed)
		w.WriteHeader(http.StatusNoContent)
	}))

	serve(t, handler, get("/"))
	assert.True(t, waited.Load(), "the response ends only once the wait is done")
	waited.Store(false)
	serve(t, handler, get("/"))
	assert.True(t, waited.Load(), "also while a flush runs")
}

// Without the idle flush in front, or with it off, nothing takes the wait:
// the caller waits itself.
func TestDeferResponseWaitWithoutIdleFlush(t *testing.T) {
	assert.False(t, DeferResponseWait(context.Background(), func() {}))
	handler := WithIdleFlush(0, func(context.Context) error { return nil })(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		assert.False(t, DeferResponseWait(r.Context(), func() {}))
	}))
	handler.ServeHTTP(httptest.NewRecorder(), get("/"))
}
