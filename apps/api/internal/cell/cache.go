package cell

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store is a cell's shared cache: answers it holds for another owner (the
// control plane today), shared by every instance of the cell. A Store is a
// second level behind each instance's memory, never the only copy of
// anything a cell needs to stay correct: losing it costs a refill, nothing
// else. An entry carries the owner's revision of the answer; a Store never
// returns an expired entry and never replaces a live entry with an older
// revision. The database's clock decides expiry, so instances with skewed
// clocks agree.
//
// The first Store is an UNLOGGED table in the cell's own Postgres (PGStore).
// Another (Valkey, a regional cache) can take its place behind this
// interface.
type Store interface {
	// Get returns the live entry under (kind, key). ok is false on a miss,
	// and on anything a Store cannot vouch for.
	Get(ctx context.Context, kind, key string) (e Entry, ok bool, err error)
	// Put keeps value under (kind, key) for ttl, unless a live entry there
	// has a newer revision.
	Put(ctx context.Context, kind, key string, value []byte, revision int64, ttl time.Duration) error
}

// Entry is what a Store holds under a key.
type Entry struct {
	Value    []byte
	Revision int64
	// Remaining is how long the entry still lives, by the store's clock.
	Remaining time.Duration
}

const (
	// cacheTimeout bounds a shared-cache read or write: a slow store must
	// cost far less than asking the owner would.
	cacheTimeout = 150 * time.Millisecond
	// cacheOpenTimeout bounds opening the store, which never runs on a
	// request's time: a request finds the store not open yet and misses.
	cacheOpenTimeout = 5 * time.Second
	// cacheRetry is how long a store that failed to open, or failed
	// cacheBreak times in a row, is left alone before it is tried again.
	cacheRetry = 30 * time.Second
	cacheBreak = 3
	// cachePurgeEvery is how often an instance deletes expired entries, a
	// bounded batch at a time; the first purge comes at a random moment
	// within it, so cold instances do not purge together.
	cachePurgeEvery = time.Minute
	cachePurgeBatch = 1000
	// cacheMaxRows is the size past which a purge also drops live entries,
	// those closest to expiring first.
	cacheMaxRows = 100000
)

// cacheDDL makes the shared cache. UNLOGGED: Postgres writes no WAL for it,
// so it is cheap, never on a read replica or standby, and empty after a
// crash or a failover, which a cache can afford. Nothing that keeps a copy
// correct (feed cursors, tombstones, placements) lives in it. No index on
// expires_at: reads go by key, the purge scans a small table, and an
// indexed column that every write changes would defeat HOT updates.
const cacheDDL = `CREATE UNLOGGED TABLE IF NOT EXISTS zitadel_nextgen.cell_cache (
	kind TEXT NOT NULL,
	key TEXT NOT NULL,
	value BYTEA NOT NULL,
	revision BIGINT NOT NULL,
	mac BYTEA NOT NULL,
	expires_at TIMESTAMPTZ NOT NULL,
	PRIMARY KEY (kind, key)
)`

// PGStore is a Store in an UNLOGGED table of the cell's own database. Every
// row carries an HMAC over what it says, keyed by the cell's own key: a row
// written by anything but this cell's server (a stray script, a restored
// copy, another cell sharing the database) is not served.
type PGStore struct {
	dsn    string
	macKey []byte

	mu       sync.Mutex
	pool     *pgxpool.Pool
	opening  bool
	opened   chan struct{} // closed when the open in flight ends
	retryAt  time.Time
	failures int
	purgeAt  time.Time
}

// NewPGStore keeps the shared cache in the database dsn names, its rows
// signed with macKey.
func NewPGStore(dsn string, macKey []byte) *PGStore {
	return &PGStore{dsn: dsn, macKey: macKey,
		purgeAt: time.Now().Add(time.Duration(rand.Int64N(int64(cachePurgeEvery))))}
}

var (
	storeOnce sync.Once
	store     Store
)

// DefaultStore is this cell's shared cache, nil on anything that is not a
// cell, on a cell without its own database or key, or when
// NEXTGEN_CELL_SHARED_CACHE is "off".
func DefaultStore() Store {
	storeOnce.Do(func() {
		cfg := Load()
		if !cfg.IsCell() || cfg.Directory == "" || os.Getenv("NEXTGEN_CELL_SHARED_CACHE") == "off" {
			return
		}
		key := cfg.hopKey(cfg.Self)
		if len(key) == 0 {
			return
		}
		m := hmac.New(sha256.New, key)
		m.Write([]byte("cell-cache"))
		// Not opened before a request needs it: a function instance can be
		// frozen between requests, and an open started then times out.
		store = NewPGStore(cfg.Directory, m.Sum(nil))
	})
	return store
}

// cacheOpenWait is how long a read waits for the store to open on a cold
// instance. Opening the pool to the cell's own database in its region costs
// a connect and a TLS handshake; the alternative, a miss, asks the control
// plane across a region (about 225 ms from iad1).
const cacheOpenWait = 150 * time.Millisecond

// cacheOpenRetrySoon is when an open that ran out of time is tried again.
const cacheOpenRetrySoon = 2 * time.Second

// ready returns the pool when the store is open and not resting after
// failures. Otherwise it starts opening in the background, at most once per
// cacheRetry, and waits up to wait for it; a caller that gets nil misses.
func (s *PGStore) ready(wait time.Duration) *pgxpool.Pool {
	s.mu.Lock()
	if time.Now().Before(s.retryAt) {
		s.mu.Unlock()
		return nil
	}
	if s.pool != nil {
		pool := s.pool
		s.mu.Unlock()
		return pool
	}
	s.startOpen()
	opened := s.opened
	s.mu.Unlock()
	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-opened:
	case <-t.C:
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pool
}

// startOpen starts opening the pool unless an open is in flight. s.mu held.
func (s *PGStore) startOpen() {
	if s.opening {
		return
	}
	s.opening = true
	s.opened = make(chan struct{})
	go s.open()
}

func (s *PGStore) open() {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), cacheOpenTimeout)
	defer cancel()
	pool, err := openPool(ctx, s.dsn)
	if err == nil {
		// openPool connects lazily; this is the first round trip.
		err = ensureCacheTable(ctx, pool)
		if err != nil {
			pool.Close()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opening = false
	defer close(s.opened)
	if err != nil {
		// An instance frozen between requests runs out its deadline
		// without having tried for long: try again soon, not after a rest.
		retry := cacheRetry
		if errors.Is(err, context.DeadlineExceeded) {
			retry = cacheOpenRetrySoon
		}
		s.retryAt = time.Now().Add(retry)
		slog.Warn("cell cache: not available", slog.Any("err", err), slog.Duration("took", time.Since(start)))
		return
	}
	slog.Info("cell cache: open", slog.Duration("took", time.Since(start)))
	s.pool = pool
}

// ensureCacheTable creates the table. Instances starting together race on
// CREATE ... IF NOT EXISTS (a duplicate type or relation error); a table
// that exists afterwards is all that counts.
func ensureCacheTable(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, cacheDDL)
	if err == nil {
		return nil
	}
	var exists bool
	if qerr := pool.QueryRow(ctx, `SELECT to_regclass('zitadel_nextgen.cell_cache') IS NOT NULL`).Scan(&exists); qerr == nil && exists {
		return nil
	}
	return fmt.Errorf("cell cache: create table: %w", err)
}

// done counts a failure towards resting the store, or clears the count.
func (s *PGStore) done(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err == nil {
		s.failures = 0
		return
	}
	s.failures++
	if s.failures >= cacheBreak {
		s.failures = 0
		s.retryAt = time.Now().Add(cacheRetry)
	}
}

// cacheKey bounds a key's size: a question can be long, its hash is not.
func cacheKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func (s *PGStore) mac(kind, key string, revision int64, value []byte) []byte {
	m := hmac.New(sha256.New, s.macKey)
	var rev [8]byte
	binary.BigEndian.PutUint64(rev[:], uint64(revision))
	for _, part := range [][]byte{[]byte(kind), []byte(key), rev[:], value} {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(part)))
		m.Write(n[:])
		m.Write(part)
	}
	return m.Sum(nil)
}

// Get implements Store.
func (s *PGStore) Get(ctx context.Context, kind, key string) (Entry, bool, error) {
	pool := s.ready(cacheOpenWait)
	if pool == nil {
		return Entry{}, false, nil
	}
	k := cacheKey(key)
	var (
		e   Entry
		mac []byte
		ms  float64
	)
	err := pool.QueryRow(ctx,
		`SELECT value, revision, mac, EXTRACT(EPOCH FROM expires_at - now()) * 1000
		FROM zitadel_nextgen.cell_cache WHERE kind = $1 AND key = $2 AND expires_at > now()`,
		kind, k).Scan(&e.Value, &e.Revision, &mac, &ms)
	if errors.Is(err, pgx.ErrNoRows) {
		s.done(nil)
		return Entry{}, false, nil
	}
	s.done(err)
	if err != nil {
		return Entry{}, false, err
	}
	if !hmac.Equal(mac, s.mac(kind, k, e.Revision, e.Value)) {
		return Entry{}, false, errors.New("cell cache: entry not signed by this cell")
	}
	e.Remaining = time.Duration(ms * float64(time.Millisecond))
	return e, true, nil
}

// Put implements Store. A live entry with a newer revision stays; an
// expired one, or one with the same revision, is replaced.
func (s *PGStore) Put(ctx context.Context, kind, key string, value []byte, revision int64, ttl time.Duration) error {
	pool := s.ready(0)
	if pool == nil {
		return nil
	}
	k := cacheKey(key)
	_, err := pool.Exec(ctx,
		`INSERT INTO zitadel_nextgen.cell_cache (kind, key, value, revision, mac, expires_at)
		VALUES ($1, $2, $3, $4, $5, now() + $6 * interval '1 millisecond')
		ON CONFLICT (kind, key) DO UPDATE SET value = EXCLUDED.value, revision = EXCLUDED.revision,
			mac = EXCLUDED.mac, expires_at = EXCLUDED.expires_at
		WHERE zitadel_nextgen.cell_cache.revision <= EXCLUDED.revision OR zitadel_nextgen.cell_cache.expires_at <= now()`,
		kind, k, value, revision, s.mac(kind, k, revision, value), ttl.Milliseconds())
	s.done(err)
	if err != nil {
		return err
	}
	s.maybePurge(pool)
	return nil
}

// maybePurge deletes a batch of expired entries in the background, at most
// once per cachePurgeEvery per instance. Reads already skip them; this only
// keeps the table small. SKIP LOCKED: purges of several instances never
// wait on each other or on a write.
func (s *PGStore) maybePurge(pool *pgxpool.Pool) {
	s.mu.Lock()
	now := time.Now()
	if now.Before(s.purgeAt) {
		s.mu.Unlock()
		return
	}
	s.purgeAt = now.Add(cachePurgeEvery)
	s.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if _, err := pool.Exec(ctx,
			`DELETE FROM zitadel_nextgen.cell_cache WHERE ctid IN (
				SELECT ctid FROM zitadel_nextgen.cell_cache WHERE expires_at < now() LIMIT $1 FOR UPDATE SKIP LOCKED)`,
			cachePurgeBatch); err != nil {
			slog.Warn("cell cache: purge failed", slog.Any("err", err))
			return
		}
		// Bounded: past cacheMaxRows (the planner's estimate, no count),
		// the entries closest to expiring go first, a batch per purge.
		if _, err := pool.Exec(ctx,
			`DELETE FROM zitadel_nextgen.cell_cache WHERE ctid IN (
				SELECT ctid FROM zitadel_nextgen.cell_cache
				WHERE (SELECT reltuples FROM pg_class WHERE oid = 'zitadel_nextgen.cell_cache'::regclass) > $1
				ORDER BY expires_at LIMIT $2 FOR UPDATE SKIP LOCKED)`,
			cacheMaxRows, cachePurgeBatch); err != nil {
			slog.Warn("cell cache: trim failed", slog.Any("err", err))
		}
	}()
}
