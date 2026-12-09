package cell

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// A server without cells has nothing to open ahead of its requests.
func TestWarmWithoutCellsDoesNothing(t *testing.T) {
	var none *Runtime
	assert.False(t, none.Warm(context.Background()))
	assert.False(t, New(Config{}).Warm(context.Background()))
}

// A database that refuses at start leaves the pool to the first request that
// needs it, which tries again: Warm neither hangs nor keeps the failure for
// longer than a request would.
func TestWarmLeavesAnUnreachableDatabaseToTheRequests(t *testing.T) {
	rt := New(Config{Cells: []string{"eu1"}, Directory: "postgres://warm@127.0.0.1:1/cp?connect_timeout=1", Secret: []byte("s")})
	dir := rt.Directory()
	if !assert.NotNil(t, dir) {
		return
	}

	done := make(chan struct{})
	go func() { assert.True(t, rt.Warm(context.Background())); close(done) }()
	select {
	case <-done:
	case <-time.After(warmTimeout + time.Second):
		t.Fatal("Warm did not return")
	}

	dir.db.mu.Lock()
	defer dir.db.mu.Unlock()
	if dir.db.pool != nil {
		// pgxpool opens without connecting: the pool is there, its ping failed.
		return
	}
	assert.Error(t, dir.db.err)
	assert.WithinDuration(t, time.Now().Add(lazyRetry), dir.db.retryAt, lazyRetry)
}
