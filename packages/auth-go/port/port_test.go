package port_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/telemetry"
)

func TestMemoryCacheExpires(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	c := port.NewMemoryCache(func() time.Time { return now }, 0)
	if err := c.Put(t.Context(), "k", []byte("v"), time.Minute); err != nil {
		t.Fatal(err)
	}
	if v, ok, _ := c.Get(t.Context(), "k"); !ok || string(v) != "v" {
		t.Fatal("missing")
	}
	now = now.Add(time.Minute)
	if _, ok, _ := c.Get(t.Context(), "k"); ok {
		t.Fatal("expired entry returned")
	}
}

func TestMemoryCacheAddIfAbsent(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	c := port.NewMemoryCache(func() time.Time { return now }, 0)
	first, _ := c.AddIfAbsent(t.Context(), "k", time.Minute)
	second, _ := c.AddIfAbsent(t.Context(), "k", time.Minute)
	now = now.Add(time.Hour)
	third, _ := c.AddIfAbsent(t.Context(), "k", time.Minute)
	if !first || second || !third {
		t.Fatal(first, second, third)
	}
}

func TestMemoryCacheRefusesWhenFull(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	c := port.NewMemoryCache(func() time.Time { return now }, 1)
	_, _ = c.AddIfAbsent(t.Context(), "a", time.Minute)
	if added, err := c.AddIfAbsent(t.Context(), "b", time.Minute); added || !errors.Is(err, failure.CodeStoreUnavailable) {
		t.Fatal(added, err)
	}
	now = now.Add(time.Hour)
	if added, err := c.AddIfAbsent(t.Context(), "b", time.Minute); !added || err != nil {
		t.Fatal(added, err)
	}
}

func TestMemoryCacheLimitsAnOwner(t *testing.T) {
	t.Parallel()
	quota := port.ZitadelQuota{Owner: "alice", Limit: 2}
	add := func(t *testing.T, c *port.ZitadelMemoryCache, key string, life time.Duration, quota port.ZitadelQuota, want port.ZitadelAddOutcome) {
		t.Helper()
		if outcome, err := c.AddWithinLimit(t.Context(), key, life, quota); err != nil || outcome != want {
			t.Fatal(key, outcome, err)
		}
	}
	t.Run("refuses a new key at the limit and still finds a used one", func(t *testing.T) {
		t.Parallel()
		c := port.NewMemoryCache(time.Now, 0)
		add(t, c, "a", time.Minute, quota, port.OutcomeAdded)
		add(t, c, "b", time.Minute, quota, port.OutcomeAdded)
		add(t, c, "c", time.Minute, quota, port.OutcomeOverLimit)
		add(t, c, "a", time.Minute, quota, port.OutcomePresent)
	})
	t.Run("does not limit another owner", func(t *testing.T) {
		t.Parallel()
		c := port.NewMemoryCache(time.Now, 0)
		add(t, c, "a", time.Minute, port.ZitadelQuota{Owner: "alice", Limit: 1}, port.OutcomeAdded)
		add(t, c, "b", time.Minute, port.ZitadelQuota{Owner: "bob", Limit: 1}, port.OutcomeAdded)
	})
	t.Run("frees room as keys expire", func(t *testing.T) {
		t.Parallel()
		now := time.Unix(0, 0)
		c := port.NewMemoryCache(func() time.Time { return now }, 0)
		add(t, c, "a", time.Second, quota, port.OutcomeAdded)
		add(t, c, "b", 5*time.Second, quota, port.OutcomeAdded)
		now = now.Add(time.Second)
		add(t, c, "c", 10*time.Second, quota, port.OutcomeAdded)
		add(t, c, "d", 10*time.Second, quota, port.OutcomeOverLimit)
		now = now.Add(4 * time.Second)
		add(t, c, "d", 10*time.Second, quota, port.OutcomeAdded)
	})
	t.Run("fails closed when the whole cache is full", func(t *testing.T) {
		t.Parallel()
		c := port.NewMemoryCache(time.Now, 1)
		add(t, c, "a", time.Minute, quota, port.OutcomeAdded)
		if _, err := c.AddWithinLimit(t.Context(), "b", time.Minute, quota); !errors.Is(err, failure.CodeStoreUnavailable) {
			t.Fatal(err)
		}
	})
}

func TestMemoryLockerRunsOneAtATime(t *testing.T) {
	t.Parallel()
	l := port.NewMemoryLocker()
	var wg sync.WaitGroup
	count := 0
	for range 50 {
		wg.Go(func() {
			_ = l.WithLock(context.Background(), "k", time.Second, func(context.Context) error {
				count++
				return nil
			})
		})
	}
	wg.Wait()
	if count != 50 {
		t.Fatal(count)
	}
}

func TestMemoryLockerWaiterGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := port.NewMemoryLocker()
		release := make(chan struct{})
		go func() {
			_ = l.WithLock(context.Background(), "k", time.Hour, func(context.Context) error { <-release; return nil })
		}()
		synctest.Wait()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		err := l.WithLock(ctx, "k", time.Hour, func(context.Context) error { return nil })
		if !errors.Is(err, failure.CodeTryAgain) || !errors.Is(err, context.DeadlineExceeded) {
			t.Error(err)
		}
		close(release)
	})
}

func TestWithDefaults(t *testing.T) {
	t.Parallel()
	s := port.ZitadelServices{}.WithDefaults()
	if s.HTTPClient == nil || s.Cache == nil || s.Locker == nil || s.Timeout != port.DefaultTimeout || s.Logger == nil {
		t.Fatal("missing default")
	}
}

func TestObserve(t *testing.T) {
	t.Parallel()
	ctx, end := observe.Start(t.Context(), nil, "x")
	end(nil)
	if ctx != t.Context() {
		t.Fatal("changed context")
	}
	var seen string
	s := port.ZitadelServices{Observer: func(ctx context.Context, op string) (context.Context, port.ZitadelOperationEnd) {
		return ctx, func(error, ...telemetry.ZitadelAttribute) { seen = op }
	}}
	_, end = observe.Start(t.Context(), s.Observer, "zitadel.login.start")
	end(nil)
	if seen != "zitadel.login.start" {
		t.Fatal(seen)
	}
}
