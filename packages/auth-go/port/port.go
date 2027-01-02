// Package port holds the small interfaces to the outside world: the cache, the
// locker and the shared services, with memory versions of the first two.
package port

import (
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/telemetry"
)

// ZitadelServices are the shared services of all parts. They hold no secrets.
type ZitadelServices struct {
	HTTPClient *http.Client
	Clock      func() time.Time
	Random     io.Reader
	Cache      ZitadelCache
	Locker     ZitadelLocker
	Timeout    time.Duration
	Logger     *slog.Logger
	// Observer receives the operations for traces and metrics. It can be nil.
	Observer ZitadelObserver
}

// DefaultTimeout is the time limit of each call when none is set.
const DefaultTimeout = 10 * time.Second

// WithDefaults returns a copy in which every unset service has its default.
func (s ZitadelServices) WithDefaults() ZitadelServices {
	if s.HTTPClient == nil {
		s.HTTPClient = &http.Client{Transport: http.DefaultTransport}
	}
	if s.Clock == nil {
		s.Clock = time.Now
	}
	if s.Random == nil {
		s.Random = rand.Reader
	}
	if s.Cache == nil {
		s.Cache = NewMemoryCache(s.Clock, 0)
	}
	if s.Locker == nil {
		s.Locker = NewMemoryLocker()
	}
	if s.Timeout <= 0 {
		s.Timeout = DefaultTimeout
	}
	if s.Logger == nil {
		s.Logger = slog.New(slog.DiscardHandler)
	}
	return s
}

// ZitadelCache keeps values with an expiry for each entry.
type ZitadelCache interface {
	Get(ctx context.Context, key string) (value []byte, found bool, err error)
	Put(ctx context.Context, key string, value []byte, life time.Duration) error
	// AddIfAbsent is atomic. It reports false when the key exists.
	AddIfAbsent(ctx context.Context, key string, life time.Duration) (added bool, err error)
	// AddWithinLimit adds the key if it is absent and its owner holds fewer
	// unexpired keys than the limit. The checks and the add are one atomic step
	// over all servers that share the cache. A key that is present answers
	// OutcomePresent, also at the limit. An unexpired key is never removed to
	// make room.
	AddWithinLimit(ctx context.Context, key string, life time.Duration, quota ZitadelQuota) (ZitadelAddOutcome, error)
}

// ZitadelQuota is who a key counts against, and how many keys that owner can
// hold.
type ZitadelQuota struct {
	Owner string
	Limit int
}

// ZitadelAddOutcome is what AddWithinLimit did.
type ZitadelAddOutcome string

// The outcomes of AddWithinLimit.
const (
	OutcomeAdded     ZitadelAddOutcome = "added"
	OutcomePresent   ZitadelAddOutcome = "present"
	OutcomeOverLimit ZitadelAddOutcome = "over_limit"
)

// ZitadelLocker lets one worker at a time do a job for one key.
type ZitadelLocker interface {
	// WithLock runs job while it holds the lock of key, for at most lease.
	WithLock(ctx context.Context, key string, lease time.Duration, job func(context.Context) error) error
}

// DefaultMaxEntries is the size limit of the memory cache.
const DefaultMaxEntries = 100_000

// ZitadelMemoryCache is a cache in memory with a maximum size. When it is full
// of live entries it refuses new ones, so that a replay check fails closed.
// Keep the size well above the limit of one owner.
type ZitadelMemoryCache struct {
	clock   func() time.Time
	max     int
	mu      sync.Mutex
	entries map[string]entry
	owners  map[string]*owned
}

type entry struct {
	value   []byte
	expires time.Time
	owner   string
	counted bool
}

// owned are the keys of one owner, and the earliest time at which one of them
// can expire.
type owned struct {
	keys    map[string]struct{}
	soonest time.Time
}

// NewMemoryCache builds a memory cache. A maxEntries of zero means the default.
func NewMemoryCache(clock func() time.Time, maxEntries int) *ZitadelMemoryCache {
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	return &ZitadelMemoryCache{clock: clock, max: maxEntries, entries: map[string]entry{}, owners: map[string]*owned{}}
}

// Get returns a copy of a live value.
func (c *ZitadelMemoryCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || !e.expires.After(c.clock()) {
		c.remove(key)
		return nil, false, nil
	}
	return append([]byte(nil), e.value...), true, nil
}

// Put stores a copy of the value.
func (c *ZitadelMemoryCache) Put(_ context.Context, key string, value []byte, life time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.put(key, value, life)
}

// AddIfAbsent stores the key when no live entry has it.
func (c *ZitadelMemoryCache) AddIfAbsent(_ context.Context, key string, life time.Duration) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok && e.expires.After(c.clock()) {
		return false, nil
	}
	if err := c.put(key, nil, life); err != nil {
		return false, err
	}
	return true, nil
}

// AddWithinLimit stores the key when no live entry has it and its owner holds
// fewer live keys than the limit.
func (c *ZitadelMemoryCache) AddWithinLimit(_ context.Context, key string, life time.Duration, quota ZitadelQuota) (ZitadelAddOutcome, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e, ok := c.entries[key]; ok && e.expires.After(c.clock()) {
		return OutcomePresent, nil
	}
	if c.held(quota) >= quota.Limit {
		return OutcomeOverLimit, nil
	}
	if err := c.put(key, nil, life); err != nil {
		return "", err
	}
	c.count(key, quota.Owner)
	return OutcomeAdded, nil
}

// held is the number of live keys of the owner. They are read one by one only
// when the limit is reached and one of them can have expired.
func (c *ZitadelMemoryCache) held(quota ZitadelQuota) int {
	o, ok := c.owners[quota.Owner]
	if !ok {
		return 0
	}
	now := c.clock()
	if len(o.keys) >= quota.Limit && !o.soonest.After(now) {
		var soonest time.Time
		for key := range o.keys {
			expires := c.entries[key].expires
			switch {
			case !expires.After(now):
				c.remove(key)
			case soonest.IsZero() || expires.Before(soonest):
				soonest = expires
			}
		}
		o.soonest = soonest
	}
	return len(o.keys)
}

// count adds a stored key to the keys of the owner.
func (c *ZitadelMemoryCache) count(key, owner string) {
	e := c.entries[key]
	e.owner, e.counted = owner, true
	c.entries[key] = e
	o, ok := c.owners[owner]
	if !ok {
		o = &owned{keys: map[string]struct{}{}, soonest: e.expires}
		c.owners[owner] = o
	}
	o.keys[key] = struct{}{}
	if e.expires.Before(o.soonest) {
		o.soonest = e.expires
	}
}

// remove drops an entry, also from the keys of its owner.
func (c *ZitadelMemoryCache) remove(key string) {
	e, ok := c.entries[key]
	delete(c.entries, key)
	if !ok || !e.counted {
		return
	}
	o := c.owners[e.owner]
	delete(o.keys, key)
	if len(o.keys) == 0 {
		delete(c.owners, e.owner)
	}
}

func (c *ZitadelMemoryCache) put(key string, value []byte, life time.Duration) error {
	now := c.clock()
	if _, ok := c.entries[key]; !ok && len(c.entries) >= c.max {
		for k, e := range c.entries {
			if !e.expires.After(now) {
				c.remove(k)
			}
		}
		if len(c.entries) >= c.max {
			return failure.New(failure.CodeStoreUnavailable)
		}
	}
	c.remove(key)
	c.entries[key] = entry{value: append([]byte(nil), value...), expires: now.Add(life)}
	return nil
}

// ZitadelMemoryLocker is a lock for each key in memory. A waiter gives up when
// its context ends.
type ZitadelMemoryLocker struct {
	mu    sync.Mutex
	locks map[string]*keyLock
}

type keyLock struct {
	held    chan struct{}
	waiters int
}

// NewMemoryLocker builds a memory locker.
func NewMemoryLocker() *ZitadelMemoryLocker {
	return &ZitadelMemoryLocker{locks: map[string]*keyLock{}}
}

// WithLock runs job while it holds the lock. The context of the job ends after
// the lease.
func (l *ZitadelMemoryLocker) WithLock(ctx context.Context, key string, lease time.Duration, job func(context.Context) error) error {
	l.mu.Lock()
	k := l.locks[key]
	if k == nil {
		k = &keyLock{held: make(chan struct{}, 1)}
		l.locks[key] = k
	}
	k.waiters++
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		if k.waiters--; k.waiters == 0 {
			delete(l.locks, key)
		}
		l.mu.Unlock()
	}()
	select {
	case k.held <- struct{}{}:
	case <-ctx.Done():
		return failure.New(failure.CodeTryAgain, failure.Cause(ctx.Err()))
	}
	defer func() { <-k.held }()
	ctx, cancel := context.WithTimeout(ctx, lease)
	defer cancel()
	return job(ctx)
}

var (
	_ ZitadelCache  = (*ZitadelMemoryCache)(nil)
	_ ZitadelLocker = (*ZitadelMemoryLocker)(nil)
)

// ZitadelObserver is told about each operation of the library, such as
// "zitadel.login.callback". The names never hold tokens, secrets or account
// names. The returned function ends the operation with its error.
type ZitadelObserver func(ctx context.Context, operation string) (context.Context, ZitadelOperationEnd)

// ZitadelOperationEnd ends an operation with its error and its attributes.
type ZitadelOperationEnd func(err error, attributes ...telemetry.ZitadelAttribute)
