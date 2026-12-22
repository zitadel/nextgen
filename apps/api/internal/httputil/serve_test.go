package httputil_test

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/httputil"
)

// freeAddress is an address nothing listens on.
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())
	return address
}

// listensAt reports whether something accepts connections at address.
func listensAt(address string) bool {
	conn, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func TestServeStopsEveryServerWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	first, second := freeAddress(t), freeAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- httputil.Serve(ctx,
			&http.Server{Addr: first, Handler: http.NotFoundHandler()},
			&http.Server{Addr: second, Handler: http.NotFoundHandler()})
	}()
	// Wait until both servers answer, then end the context.
	require.Eventually(t, func() bool { return listensAt(first) && listensAt(second) }, 5*time.Second, 10*time.Millisecond)

	cancel()

	require.NoError(t, <-done)
	assert.False(t, listensAt(first))
	assert.False(t, listensAt(second))
}

func TestServeStopsTheOthersWhenOneFails(t *testing.T) {
	t.Parallel()
	// Hold a port, so the second server cannot bind it.
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = taken.Close() })
	healthy := freeAddress(t)
	done := make(chan error, 1)
	go func() {
		done <- httputil.Serve(context.Background(),
			&http.Server{Addr: healthy, Handler: http.NotFoundHandler()},
			&http.Server{Addr: taken.Addr().String(), Handler: http.NotFoundHandler()})
	}()

	// One failing server ends Serve with its error, and the healthy one stops too.
	select {
	case err := <-done:
		assert.ErrorContains(t, err, "address already in use")
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return after one server failed")
	}
	assert.False(t, listensAt(healthy), "the healthy server was stopped too")
}

func TestServeStopsAcceptingOnEveryServerWhileOneDrains(t *testing.T) {
	t.Parallel()
	slow, other := freeAddress(t), freeAddress(t)
	started, release := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- httputil.Serve(ctx,
			&http.Server{Addr: slow, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				close(started)
				<-release
			})},
			&http.Server{Addr: other, Handler: http.NotFoundHandler()})
	}()
	require.Eventually(t, func() bool { return listensAt(slow) && listensAt(other) }, 5*time.Second, 10*time.Millisecond)
	// A request that stays in flight keeps the slow server draining.
	go func() {
		response, err := http.Get("http://" + slow)
		if err == nil {
			_ = response.Body.Close()
		}
	}()
	<-started

	// The other server must stop accepting while the slow one still drains.
	cancel()

	assert.Eventually(t, func() bool { return !listensAt(other) }, 5*time.Second, 10*time.Millisecond,
		"the other server stopped accepting while the slow one still drains")
	close(release)
	require.NoError(t, <-done)
}
