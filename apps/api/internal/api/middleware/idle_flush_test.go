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

func TestWithIdleFlushFlushesWhenTheLastRequestEnds(t *testing.T) {
	var flushes atomic.Int32
	handler := WithIdleFlush(time.Second, func(ctx context.Context) error {
		_, ok := ctx.Deadline()
		assert.True(t, ok, "the flush is bounded")
		flushes.Add(1)
		return nil
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.EqualValues(t, 1, flushes.Load())
}

func TestWithIdleFlushSkipsWhileAnotherRequestIsInFlight(t *testing.T) {
	var flushes atomic.Int32
	release := make(chan struct{})
	entered := make(chan struct{})
	handler := WithIdleFlush(time.Second, func(context.Context) error {
		flushes.Add(1)
		return nil
	})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/long" {
			close(entered)
			<-release
		}
	}))

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/long", nil))
	}()
	<-entered

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/short", nil))
	assert.Zero(t, flushes.Load(), "the long request keeps the instance running")

	close(release)
	wg.Wait()
	assert.EqualValues(t, 1, flushes.Load(), "the request that leaves the server idle flushes")
}

func TestWithIdleFlushFlushesAfterAPanic(t *testing.T) {
	var flushes atomic.Int32
	handler := WithIdleFlush(time.Second, func(context.Context) error {
		flushes.Add(1)
		return nil
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))

	require.Panics(t, func() {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	})
	assert.EqualValues(t, 1, flushes.Load())

	// The count went back to zero: the next request flushes again.
	handler = WithIdleFlush(time.Second, func(context.Context) error {
		flushes.Add(1)
		return nil
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	assert.EqualValues(t, 2, flushes.Load())
}

func TestWithIdleFlushOutlivesAClientThatLeft(t *testing.T) {
	var flushErr error
	handler := WithIdleFlush(time.Second, func(ctx context.Context) error {
		flushErr = ctx.Err()
		return errors.New("logged, not returned")
	})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx))

	assert.NoError(t, flushErr, "a request the client cancelled still flushes")
}

func TestWithIdleFlushOffReturnsNext(t *testing.T) {
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	called := false
	flush := func(context.Context) error { called = true; return nil }

	for _, timeout := range []time.Duration{0, -time.Second} {
		WithIdleFlush(timeout, flush)(next).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}
	WithIdleFlush(time.Second, nil)(next).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	assert.False(t, called)
}

func TestWithIdleFlushLetsTheExportOutliveTheWait(t *testing.T) {
	release := make(chan struct{})
	exported := make(chan error, 1)
	handler := WithIdleFlush(10*time.Millisecond, func(ctx context.Context) error {
		<-release
		exported <- ctx.Err()
		return nil
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))

	served := make(chan struct{})
	go func() {
		defer close(served)
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	}()
	select {
	case <-served:
	case <-time.After(5 * time.Second):
		t.Fatal("the response waited for the export, not the timeout")
	}

	close(release)
	select {
	case err := <-exported:
		assert.NoError(t, err, "the export is not cancelled when the wait ends")
	case <-time.After(5 * time.Second):
		t.Fatal("the export did not finish")
	}
}

func TestWithIdleFlushHoldsADeclaredBodyUntilTheFlush(t *testing.T) {
	body := bytes.Repeat([]byte("telemetry"), 16<<10)
	flushing := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(WithIdleFlush(5*time.Second, func(context.Context) error {
		close(flushing)
		<-release
		return nil
	})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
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
	require.NoError(t, err, "the headers arrive while the flush runs")
	t.Cleanup(func() { _ = response.Body.Close() })

	read := make(chan []byte, 1)
	go func() {
		got, _ := io.ReadAll(response.Body)
		read <- got
	}()
	<-flushing
	select {
	case <-read:
		t.Fatal("the response ended before the flush finished")
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	select {
	case got := <-read:
		assert.Equal(t, body, got)
	case <-time.After(5 * time.Second):
		t.Fatal("the response did not end after the flush")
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

// A wait the handler hands over runs alongside the flush: the response waits
// for the longer of the two, and ends only once both are done.
func TestWithIdleFlushRunsHandedOverWaitsAlongsideTheFlush(t *testing.T) {
	flushStarted := make(chan struct{})
	waitStarted := make(chan struct{})
	var waitDone atomic.Bool
	handler := WithIdleFlush(time.Second, func(context.Context) error {
		close(flushStarted)
		select {
		case <-waitStarted:
		case <-time.After(time.Second):
			t.Error("the handed-over wait did not run alongside the flush")
		}
		return nil
	})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handed := DeferResponseWait(r.Context(), func() {
			close(waitStarted)
			select {
			case <-flushStarted:
			case <-time.After(time.Second):
				t.Error("the flush did not run alongside the handed-over wait")
			}
			waitDone.Store(true)
		})
		assert.True(t, handed)
		w.WriteHeader(http.StatusNoContent)
	}))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.True(t, waitDone.Load(), "the response ends only once the wait is done")
}

// A request that does not leave the server idle does not flush, but still
// waits for what its handler handed over.
func TestWithIdleFlushRunsHandedOverWaitsWithoutAFlush(t *testing.T) {
	release := make(chan struct{})
	entered := make(chan struct{})
	var flushes atomic.Int32
	var waited atomic.Bool
	handler := WithIdleFlush(time.Second, func(context.Context) error {
		flushes.Add(1)
		return nil
	})(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/long" {
			close(entered)
			<-release
			return
		}
		DeferResponseWait(r.Context(), func() { waited.Store(true) })
	}))

	var wg sync.WaitGroup
	wg.Go(func() {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/long", nil))
	})
	<-entered
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/short", nil))
	assert.True(t, waited.Load())
	assert.Zero(t, flushes.Load())
	close(release)
	wg.Wait()
	assert.EqualValues(t, 1, flushes.Load())
}

// Without the idle flush in front, or with it off, nothing takes the wait:
// the caller waits itself.
func TestDeferResponseWaitWithoutIdleFlush(t *testing.T) {
	assert.False(t, DeferResponseWait(context.Background(), func() {}))
	handler := WithIdleFlush(0, func(context.Context) error { return nil })(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		assert.False(t, DeferResponseWait(r.Context(), func() {}))
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
}
