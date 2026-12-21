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
	require.Eventually(t, func() bool { return listensAt(first) && listensAt(second) }, 5*time.Second, 10*time.Millisecond)

	cancel()

	require.NoError(t, <-done)
	assert.False(t, listensAt(first))
	assert.False(t, listensAt(second))
}

func TestServeStopsTheOthersWhenOneFails(t *testing.T) {
	t.Parallel()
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

	select {
	case err := <-done:
		assert.ErrorContains(t, err, "address already in use")
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not return after one server failed")
	}
	assert.False(t, listensAt(healthy), "the healthy server was stopped too")
}
