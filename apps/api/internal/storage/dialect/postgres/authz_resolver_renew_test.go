package postgres

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A failed renewal is not tried again on every request: the next one waits
// out the backoff. A running one is never started twice.
func TestRenewInBackgroundBacksOffAfterFailure(t *testing.T) {
	now := time.Unix(1_000, 0)
	catalogIndexNow = func() time.Time { return now }
	t.Cleanup(func() { catalogIndexNow = time.Now; catalogRenewals.Delete("test") })

	var runs atomic.Int32
	done := make(chan struct{}, 4)
	fail := func(context.Context) error {
		runs.Add(1)
		done <- struct{}{}
		return errors.New("down")
	}
	var s authzResolverStatements
	s.renewInBackground("test", fail)
	<-done
	require.Eventually(t, func() bool {
		v, _ := catalogRenewals.Load("test")
		return !v.(*catalogRenewal).running.Load()
	}, time.Second, time.Millisecond)

	s.renewInBackground("test", fail)
	assert.Never(t, func() bool { return runs.Load() > 1 }, 50*time.Millisecond, 5*time.Millisecond, "within the backoff")

	now = now.Add(catalogRenewBackoff)
	s.renewInBackground("test", fail)
	<-done
	assert.Equal(t, int32(2), runs.Load())
}

func TestRenewInBackgroundRunsOneAtATime(t *testing.T) {
	t.Cleanup(func() { catalogRenewals.Delete("one") })
	release := make(chan struct{})
	var runs atomic.Int32
	block := func(context.Context) error {
		runs.Add(1)
		<-release
		return nil
	}
	var s authzResolverStatements
	s.renewInBackground("one", block)
	require.Eventually(t, func() bool { return runs.Load() == 1 }, time.Second, time.Millisecond)
	s.renewInBackground("one", block)
	close(release)
	assert.Never(t, func() bool { return runs.Load() > 1 }, 50*time.Millisecond, 5*time.Millisecond)
}
