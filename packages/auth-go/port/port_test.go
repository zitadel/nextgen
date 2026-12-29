package port_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/telemetry"
)

func TestExpiresAnEntry(t *testing.T) {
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

func TestAddsOnlyIfAbsent(t *testing.T) {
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
}

func TestFreesExpiredEntriesBeforeItRefuses(t *testing.T) {
	t.Parallel()
	now := time.Unix(0, 0)
	c := port.NewMemoryCache(func() time.Time { return now }, 1)
	_, _ = c.AddIfAbsent(t.Context(), "a", time.Minute)
	now = now.Add(time.Hour)
	if added, err := c.AddIfAbsent(t.Context(), "b", time.Minute); !added || err != nil {
		t.Fatal(added, err)
	}
}

func TestNeverEvictsAMarkerToMakeRoomForAValue(t *testing.T) {
	t.Parallel()
	c := port.NewMemoryCache(time.Now, 1)
	if added, err := c.AddIfAbsent(t.Context(), "used", time.Minute); !added || err != nil {
		t.Fatal(added, err)
	}
	if err := c.Put(t.Context(), "b", []byte("2"), time.Minute); !errors.Is(err, failure.CodeStoreUnavailable) {
		t.Fatal(err)
	}
	if added, err := c.AddIfAbsent(t.Context(), "used", time.Minute); added || err != nil {
		t.Fatal(added, err)
	}
}


func addWithinLimit(t *testing.T, c *port.ZitadelMemoryCache, key string, life time.Duration, quota port.ZitadelQuota, want port.ZitadelAddOutcome) {
	t.Helper()
	if outcome, err := c.AddWithinLimit(t.Context(), key, life, quota); err != nil || outcome != want {
		t.Fatal(key, outcome, err)
	}
}

func TestRefusesANewKeyAtTheLimitAndStillFindsAUsedOne(t *testing.T) {
	t.Parallel()
	quota := port.ZitadelQuota{Owner: "alice", Limit: 2}
	c := port.NewMemoryCache(time.Now, 0)
	addWithinLimit(t, c, "a", time.Minute, quota, port.OutcomeAdded)
	addWithinLimit(t, c, "b", time.Minute, quota, port.OutcomeAdded)
	addWithinLimit(t, c, "c", time.Minute, quota, port.OutcomeOverLimit)
	addWithinLimit(t, c, "a", time.Minute, quota, port.OutcomePresent)
}

func TestDoesNotLimitAnotherOwner(t *testing.T) {
	t.Parallel()
	c := port.NewMemoryCache(time.Now, 0)
	addWithinLimit(t, c, "a", time.Minute, port.ZitadelQuota{Owner: "alice", Limit: 1}, port.OutcomeAdded)
	addWithinLimit(t, c, "b", time.Minute, port.ZitadelQuota{Owner: "bob", Limit: 1}, port.OutcomeAdded)
}

func TestFreesRoomAsKeysExpire(t *testing.T) {
	t.Parallel()
	quota := port.ZitadelQuota{Owner: "alice", Limit: 2}
	now := time.Unix(0, 0)
	c := port.NewMemoryCache(func() time.Time { return now }, 0)
	addWithinLimit(t, c, "a", time.Second, quota, port.OutcomeAdded)
	addWithinLimit(t, c, "b", 5*time.Second, quota, port.OutcomeAdded)
	now = now.Add(time.Second)
	addWithinLimit(t, c, "c", 10*time.Second, quota, port.OutcomeAdded)
	addWithinLimit(t, c, "d", 10*time.Second, quota, port.OutcomeOverLimit)
	now = now.Add(4 * time.Second)
	addWithinLimit(t, c, "d", 10*time.Second, quota, port.OutcomeAdded)
}

func TestFailsClosedWhenTheWholeCacheIsFull(t *testing.T) {
	t.Parallel()
	quota := port.ZitadelQuota{Owner: "alice", Limit: 2}
	c := port.NewMemoryCache(time.Now, 1)
	addWithinLimit(t, c, "a", time.Minute, quota, port.OutcomeAdded)
	if _, err := c.AddWithinLimit(t.Context(), "b", time.Minute, quota); !errors.Is(err, failure.CodeStoreUnavailable) {
		t.Fatal(err)
	}
}

func TestRunsFiftyJobsOfOneKey(t *testing.T) {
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

func TestRunsOneJobAtATimeForAKey(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := port.NewMemoryLocker()
		var order []string
		gate := make(chan struct{})
		job := func(name string, hold bool) func(context.Context) error {
			return func(context.Context) error {
				order = append(order, "start "+name)
				if hold {
					<-gate
				}
				order = append(order, "end "+name)
				return nil
			}
		}
		var wg sync.WaitGroup
		wg.Go(func() {
			_ = l.WithLock(context.Background(), "k", time.Hour, job("a", true))
		})
		synctest.Wait()
		wg.Go(func() {
			_ = l.WithLock(context.Background(), "k", time.Hour, job("b", false))
		})
		synctest.Wait()
		if want := []string{"start a"}; !slices.Equal(order, want) {
			t.Fatal(order)
		}
		close(gate)
		wg.Wait()
		if want := []string{"start a", "end a", "start b", "end b"}; !slices.Equal(order, want) {
			t.Fatal(order)
		}
	})
}

func TestReleasesTheLockWhenAJobFails(t *testing.T) {
	t.Parallel()
	l := port.NewMemoryLocker()
	boom := errors.New("boom")
	if err := l.WithLock(t.Context(), "k", time.Second, func(context.Context) error { return boom }); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if err := l.WithLock(t.Context(), "k", time.Second, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestGivesTryAgainWhenTheWaitRunsOut(t *testing.T) {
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

func TestKeepsTheLockAfterAWaiterGivesUp(t *testing.T) {
	for _, how := range []string{"timeout", "cancel"} {
		t.Run(how, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := port.NewMemoryLocker()
				release := make(chan struct{})
				var holder sync.WaitGroup
				holder.Go(func() {
					_ = l.WithLock(context.Background(), "k", time.Hour, func(context.Context) error { <-release; return nil })
				})
				synctest.Wait()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if how == "timeout" {
					ctx, cancel = context.WithTimeout(t.Context(), time.Second)
					defer cancel()
				}
				quitErr := make(chan error, 1)
				go func() {
					quitErr <- l.WithLock(ctx, "k", time.Hour, func(context.Context) error { return nil })
				}()
				if how == "cancel" {
					cancel()
				}
				if err := <-quitErr; !errors.Is(err, failure.CodeTryAgain) {
					t.Fatal(err)
				}
				var started bool
				var later sync.WaitGroup
				later.Go(func() {
					_ = l.WithLock(context.Background(), "k", time.Hour, func(context.Context) error { started = true; return nil })
				})
				synctest.Wait()
				if started {
					t.Fatal("a waiter that gave up let a later caller in")
				}
				close(release)
				holder.Wait()
				later.Wait()
				if !started {
					t.Fatal("later caller never ran")
				}
			})
		})
	}
}

func TestWithDefaults(t *testing.T) {
	t.Parallel()
	s := port.ZitadelServices{}.WithDefaults()
	if s.HTTPClient == nil || s.Cache == nil || s.Locker == nil || s.Timeout != port.DefaultTimeout || s.Logger == nil {
		t.Fatal("missing default")
	}
}

func TestKeepsWhatWasPassed(t *testing.T) {
	t.Parallel()
	client := &http.Client{}
	s := port.ZitadelServices{HTTPClient: client, Timeout: time.Millisecond}.WithDefaults()
	if s.HTTPClient != client || s.Timeout != time.Millisecond {
		t.Fatal(s.HTTPClient, s.Timeout)
	}
}


func TestRunsTheWorkUnchangedWhenNothingListens(t *testing.T) {
	t.Parallel()
	ctx, end := observe.Start(t.Context(), nil, "x")
	end(nil)
	if ctx != t.Context() {
		t.Fatal("changed context")
	}
}

func TestPublishesTheOperationToAListener(t *testing.T) {
	t.Parallel()
	var seen string
	s := port.ZitadelServices{Observer: func(ctx context.Context, op string) (context.Context, port.ZitadelOperationEnd) {
		return ctx, func(error, ...telemetry.ZitadelAttribute) { seen = op }
	}}
	_, end := observe.Start(t.Context(), s.Observer, "zitadel.login.start")
	end(nil)
	if seen != "zitadel.login.start" {
		t.Fatal(seen)
	}
}
