package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
