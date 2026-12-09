package cell

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hungDSN is a database that accepts connections and never answers: a host
// that froze, a route that drops packets after the handshake. Unlike one
// that refuses, it costs a caller whatever it is willing to wait.
func hungDSN(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var mu sync.Mutex
	var conns []net.Conn
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			conns = append(conns, c)
			mu.Unlock()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, c := range conns {
			_ = c.Close()
		}
	})
	return "postgres://u:p@" + ln.Addr().String() + "/cp?sslmode=disable"
}

// serveTimed serves one GET on h under a deadline far longer than any bound
// the cell keeps, and says how long it took.
func serveTimed(h http.Handler, path string) (time.Duration, int) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	w := httptest.NewRecorder()
	start := time.Now()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
	return time.Since(start), w.Code
}

var servedHere = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

// TestEndUsersDoNotWaitOnHungControlPlaneDatabases: with both of the control
// plane's databases hanging, an end user's request for a project this
// instance never placed waits at most PlatformReadTimeout, and the next one
// not at all; a project it placed before is served from that placement.
func TestEndUsersDoNotWaitOnHungControlPlaneDatabases(t *testing.T) {
	rt := New(Config{Self: "us1", PlatformDSN: hungDSN(t), PlatformPrimaryDSN: hungDSN(t), Secret: []byte("s")})
	h := rt.Wrap(servedHere)
	bound := PlatformReadTimeout + 500*time.Millisecond

	took, code := serveTimed(h, "/oauth/proj_new/authorize")
	assert.Less(t, took, bound, "a placement neither database answers")
	assert.Equal(t, http.StatusServiceUnavailable, code)
	took, code = serveTimed(h, "/oauth/proj_new/authorize")
	assert.Less(t, took, 100*time.Millisecond, "a placement that could not be read is not read again at once")
	assert.Equal(t, http.StatusServiceUnavailable, code)

	pf := rt.Platform()
	pf.plMu.Lock()
	pf.pl["proj_mine"] = placementEntry{pl: Placement{ProjectID: "proj_mine", Cell: "us1"}, found: true, until: time.Now().Add(-time.Second)}
	pf.plMu.Unlock()
	for i := range 3 {
		took, code := serveTimed(h, "/oauth/proj_mine/authorize")
		assert.Equal(t, http.StatusOK, code, "the placement read before is served")
		if i > 0 {
			bound = 100 * time.Millisecond
		}
		assert.Less(t, took, bound, "request %d", i)
	}
}

// TestARequestDoesNotProbeTheCopy: the span says where platform reads went
// at the last probe; a request never waits for a probe of a copy that hangs,
// even when the last one is old (an instance that was frozen).
func TestARequestDoesNotProbeTheCopy(t *testing.T) {
	rt := New(Config{Self: "us1", PlatformDSN: hungDSN(t), PlatformPrimaryDSN: hungDSN(t), Secret: []byte("s")})
	pf := rt.Platform()
	pf.state.Store(&platformState{replicaOK: true, primaryOK: true, primaryKnown: true, probedAt: time.Now().Add(-time.Minute)})
	pf.pl["proj_mine"] = placementEntry{pl: Placement{ProjectID: "proj_mine", Cell: "us1"}, found: true, until: time.Now().Add(time.Hour)}
	h := rt.Wrap(servedHere)
	for range 3 {
		took, code := serveTimed(h, "/oauth/proj_mine/authorize")
		assert.Equal(t, http.StatusOK, code)
		assert.Less(t, took, 100*time.Millisecond)
		time.Sleep(probeFresh)
	}
}

// TestAPlacementIsKeptFromWhenItWasRead: the copy names no cell for a
// project and the primary hangs, so the copy's answer stands after the
// confirmation's wait; it is kept placementMissTTL from then, not from
// before the reads. Runs against Postgres (ZITADEL_TEST_POSTGRES_URL) as
// the copy.
func TestAPlacementIsKeptFromWhenItWasRead(t *testing.T) {
	dsn := os.Getenv("ZITADEL_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("ZITADEL_TEST_POSTGRES_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer admin.Close()
	_, err = admin.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS zitadel_nextgen;
		CREATE TABLE IF NOT EXISTS zitadel_nextgen.project_registry (
		project_id TEXT PRIMARY KEY, name TEXT NOT NULL, origins JSONB NOT NULL DEFAULT '[]',
		cell TEXT NOT NULL DEFAULT '', jurisdiction TEXT NOT NULL DEFAULT '', edge_cache TEXT NOT NULL DEFAULT 'jurisdiction',
		state TEXT NOT NULL DEFAULT 'active', created_by TEXT,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now())`)
	require.NoError(t, err)

	p := newPlatform(Config{Self: "us1", PlatformDSN: dsn, PlatformPrimaryDSN: hungDSN(t)})
	p.probeLoop.Do(func() {})
	p.state.Store(&platformState{replicaOK: true, primaryOK: true, primaryKnown: true, probedAt: time.Now()})
	_, found, err := p.Placement(ctx, "proj_nowhere")
	require.NoError(t, err)
	assert.False(t, found)
	read := time.Now()
	assert.WithinDuration(t, read.Add(placementMissTTL), p.pl["proj_nowhere"].until, 100*time.Millisecond)
}

// TestRequestsThatReadAtOnceLogOneFailure: requests that find the same
// placement unread and both databases hanging wait together and log the
// failure once.
func TestRequestsThatReadAtOnceLogOneFailure(t *testing.T) {
	var logged atomic.Int32
	previous := slog.Default()
	slog.SetDefault(slog.New(countingHandler{msg: "cell: placement read failed", n: &logged}))
	t.Cleanup(func() { slog.SetDefault(previous) })
	rt := New(Config{Self: "us1", PlatformDSN: hungDSN(t), PlatformPrimaryDSN: hungDSN(t), Secret: []byte("s")})
	h := rt.Wrap(servedHere)

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { serveTimed(h, "/oauth/proj_new/authorize") })
	}
	wg.Wait()
	assert.Equal(t, int32(1), logged.Load())
}

type countingHandler struct {
	msg string
	n   *atomic.Int32
}

func (h countingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h countingHandler) Handle(_ context.Context, r slog.Record) error {
	if r.Message == h.msg {
		h.n.Add(1)
	}
	return nil
}
func (h countingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h countingHandler) WithGroup(string) slog.Handler      { return h }
