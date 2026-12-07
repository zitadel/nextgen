package server

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRetrySetPeriodic_SucceedsAfterFailures(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	retrySetPeriodic(ctx, time.Millisecond, 5*time.Millisecond, func(context.Context) error {
		if calls.Add(1) < 3 {
			return errors.New("transient")
		}
		return nil
	})
	assert.GreaterOrEqual(t, calls.Load(), int32(3))
}

func TestRetrySetPeriodic_StopsOnCancel(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	ctx, cancel := context.WithCancel(t.Context())

	started := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		retrySetPeriodic(ctx, time.Millisecond, 5*time.Millisecond, func(context.Context) error {
			if calls.Add(1) == 1 {
				close(started)
			}
			return errors.New("still down")
		})
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("first retry attempt did not run")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("retry did not stop on cancel")
	}
	require.Greater(t, calls.Load(), int32(0))
}
