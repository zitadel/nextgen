package cell

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// memStore is a Store in memory, standing in for the cell's shared table:
// what one Remote (instance) writes, another reads.
type memStore struct {
	mu   sync.Mutex
	rows map[string]memRow
}

type memRow struct {
	value    []byte
	revision int64
	expires  time.Time
}

func newMemStore() *memStore { return &memStore{rows: map[string]memRow{}} }

func (m *memStore) Get(_ context.Context, kind, key string) (Entry, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[kind+"|"+key]
	now := time.Now()
	if !ok || !r.expires.After(now) {
		return Entry{}, false, nil
	}
	return Entry{Value: r.value, Revision: r.revision, Remaining: r.expires.Sub(now)}, true, nil
}

func (m *memStore) Put(_ context.Context, kind, key string, value []byte, revision int64, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	if r, ok := m.rows[kind+"|"+key]; ok && r.revision > revision && r.expires.After(now) {
		return nil
	}
	m.rows[kind+"|"+key] = memRow{value: value, revision: revision, expires: now.Add(ttl)}
	return nil
}

// set overwrites a row whatever it holds, as a misbehaving writer would.
func (m *memStore) set(kind, key string, value []byte, revision int64, expires time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[kind+"|"+key] = memRow{value: value, revision: revision, expires: expires}
}

func (m *memStore) only(t *testing.T) (string, memRow) {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.rows) != 1 {
		t.Fatalf("shared cache holds %d rows, want 1", len(m.rows))
	}
	for k, r := range m.rows {
		return k, r
	}
	return "", memRow{}
}

// sibling is another instance of the same cell: its own memory, the same
// control plane and shared cache.
func (rig *checkRig) sibling() *Remote {
	return &Remote{cfg: rig.remote.cfg, http: rig.remote.http, shared: rig.remote.shared, cache: map[string]cachedCheck{}}
}

func TestRemoteSharesAnswersAcrossInstances(t *testing.T) {
	rig := newCheckRig(t)
	shared := newMemStore()
	rig.remote.shared = shared
	rig.allowed.Store(true)
	ctx := context.Background()

	if allowed, _, err := rig.remote.CheckAuthz(ctx, personCheck("proj_eu")); err != nil || !allowed {
		t.Fatalf("first check = %v %v", allowed, err)
	}
	other := rig.sibling()
	if allowed, _, err := other.CheckAuthz(ctx, personCheck("proj_eu")); err != nil || !allowed {
		t.Fatalf("sibling check = %v %v", allowed, err)
	}
	if n := rig.calls.Load(); n != 1 {
		t.Fatalf("the sibling asked the control plane again: %d calls", n)
	}

	// A request carrying a newer revision skips the shared answer too.
	time.Sleep(2 * time.Millisecond)
	third := rig.sibling()
	if _, _, err := third.CheckAuthz(WithMinRevision(ctx, time.Now().UnixMilli()), personCheck("proj_eu")); err != nil {
		t.Fatal(err)
	}
	if n := rig.calls.Load(); n != 2 {
		t.Fatalf("a newer revision was answered from the shared cache: %d calls", n)
	}
}

func TestRemoteBoundsWhatTheSharedCacheSays(t *testing.T) {
	rig := newCheckRig(t)
	shared := newMemStore()
	rig.remote.shared = shared
	rig.allowed.Store(true)
	ctx := context.Background()
	if _, _, err := rig.remote.CheckAuthz(ctx, personCheck("proj_eu")); err != nil {
		t.Fatal(err)
	}
	row, r := shared.only(t)
	kind, key, _ := strings.Cut(row, "|")
	var a CheckAnswer
	if err := json.Unmarshal(r.value, &a); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		edit func() ([]byte, int64, time.Time)
	}{
		{"an allow older than its TTL, whatever its expiry says", func() ([]byte, int64, time.Time) {
			old := a
			old.Revision = time.Now().Add(-authzCacheTTL - revisionSlack - time.Second).UnixMilli()
			raw, _ := json.Marshal(old)
			return raw, old.Revision, time.Now().Add(time.Hour)
		}},
		{"a revision from the future", func() ([]byte, int64, time.Time) {
			future := a
			future.Revision = time.Now().Add(time.Hour).UnixMilli()
			raw, _ := json.Marshal(future)
			return raw, future.Revision, time.Now().Add(time.Hour)
		}},
		{"a value that does not match its revision", func() ([]byte, int64, time.Time) {
			return r.value, a.Revision + 1, time.Now().Add(time.Hour)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			value, revision, expires := tc.edit()
			shared.set(kind, key, value, revision, expires)
			before := rig.calls.Load()
			if _, _, err := rig.sibling().CheckAuthz(ctx, personCheck("proj_eu")); err != nil {
				t.Fatal(err)
			}
			if rig.calls.Load() != before+1 {
				t.Fatal("served from the shared cache")
			}
		})
	}
}

func TestRemoteWorksWithoutTheSharedCache(t *testing.T) {
	rig := newCheckRig(t)
	rig.remote.shared = failingStore{}
	rig.allowed.Store(true)
	ctx := context.Background()
	for range 2 {
		if allowed, _, err := rig.remote.CheckAuthz(ctx, personCheck("proj_eu")); err != nil || !allowed {
			t.Fatalf("check = %v %v", allowed, err)
		}
	}
	if n := rig.calls.Load(); n != 1 {
		t.Fatalf("memory did not keep the answer: %d calls", n)
	}
}

type failingStore struct{}

func (failingStore) Get(context.Context, string, string) (Entry, bool, error) {
	return Entry{}, false, context.DeadlineExceeded
}

func (failingStore) Put(context.Context, string, string, []byte, int64, time.Duration) error {
	return context.DeadlineExceeded
}

// TestPGStore runs against a real Postgres when ZITADEL_TEST_POSTGRES_URL
// names one.
func TestPGStore(t *testing.T) {
	dsn := os.Getenv("ZITADEL_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("ZITADEL_TEST_POSTGRES_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS zitadel_nextgen; DROP TABLE IF EXISTS zitadel_nextgen.cell_cache`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), `DROP TABLE IF EXISTS zitadel_nextgen.cell_cache`) })
	// The deploy's migrate makes the table; migrators running together
	// take turns.
	migrators := make(chan error, 4)
	for range 4 {
		go func() { migrators <- migrate(ctx, Config{Self: "eu1", Directory: dsn}) }()
	}
	for range 4 {
		if err := <-migrators; err != nil {
			t.Fatal(err)
		}
	}

	// Instances starting together all open it.
	stores := make([]*PGStore, 8)
	for i := range stores {
		stores[i] = NewPGStore(dsn, []byte("mac-key"))
		stores[i].ready(0)
	}
	deadline := time.Now().Add(10 * time.Second)
	for _, s := range stores {
		for s.ready(0) == nil {
			if time.Now().After(deadline) {
				t.Fatal("a store did not open")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	s := stores[0]

	if err := s.Put(ctx, "k", "q", []byte("v2"), 2, time.Minute); err != nil {
		t.Fatal(err)
	}
	// An older revision does not replace a live newer one.
	if err := s.Put(ctx, "k", "q", []byte("v1"), 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	e, ok, err := stores[1].Get(ctx, "k", "q")
	if err != nil || !ok || string(e.Value) != "v2" || e.Revision != 2 {
		t.Fatalf("get = %+v %v %v", e, ok, err)
	}
	if e.Remaining <= 50*time.Second || e.Remaining > time.Minute {
		t.Fatalf("remaining = %v", e.Remaining)
	}

	// An expired row is not served, and an older revision replaces it.
	if _, err := admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_cache SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Get(ctx, "k", "q"); ok {
		t.Fatal("served an expired row")
	}
	if err := s.Put(ctx, "k", "q", []byte("v1"), 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	if e, ok, _ := s.Get(ctx, "k", "q"); !ok || string(e.Value) != "v1" {
		t.Fatalf("expired row was not replaced: %+v %v", e, ok)
	}

	// A row this cell did not sign is not served.
	if _, err := admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_cache SET value = 'forged'`); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.Get(ctx, "k", "q"); ok || err == nil {
		t.Fatalf("served a forged row: %v %v", ok, err)
	}
	other := NewPGStore(dsn, []byte("another-cell"))
	for other.ready(0) == nil {
		time.Sleep(20 * time.Millisecond)
	}
	if err := other.Put(ctx, "k", "q2", []byte("x"), 1, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Get(ctx, "k", "q2"); ok {
		t.Fatal("served a row another key signed")
	}
}

// TestPGStoreFirstReadWaitsForTheOpen: a cold instance's first read waits
// for the store to open instead of missing.
func TestPGStoreFirstReadWaitsForTheOpen(t *testing.T) {
	dsn := os.Getenv("ZITADEL_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("ZITADEL_TEST_POSTGRES_URL not set")
	}
	if err := migrate(context.Background(), Config{Self: "eu1", Directory: dsn}); err != nil {
		t.Fatal(err)
	}
	s := NewPGStore(dsn, []byte("k"))
	if s.ready(5*time.Second) == nil {
		t.Fatal("the first read did not get the store")
	}
	t.Cleanup(func() {
		if pool := s.ready(0); pool != nil {
			_, _ = pool.Exec(context.Background(), `DROP TABLE IF EXISTS zitadel_nextgen.cell_cache`)
		}
	})
	cold := NewPGStore("postgres://nobody@127.0.0.1:1/none?connect_timeout=1", []byte("k"))
	start := time.Now()
	if cold.ready(50*time.Millisecond) != nil {
		t.Fatal("an unreachable store answered")
	}
	if time.Since(start) > time.Second {
		t.Fatal("a read waited past its bound")
	}
}
