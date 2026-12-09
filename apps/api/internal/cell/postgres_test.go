//go:build postgres_integration

package cell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	v2postgres "github.com/zitadel/nextgen/internal/storage/dialect/postgres"
	"github.com/zitadel/nextgen/internal/storage/testdb"
)

// testDSN is a Postgres database the server's migrations ran on, as a
// control plane's and a cell's own database are before the cell migrations.
var testDSN string

func TestMain(m *testing.M) {
	os.Exit(runWithPostgres(m))
}

func runWithPostgres(m *testing.M) int {
	ctx := context.Background()
	dsn, stop, err := testdb.PostgresDSN(ctx)
	if err != nil {
		slog.Error("failed to start the test database", "error", err)
		return 1
	}
	defer stop()
	dialect, err := v2postgres.DecodeConfig(dsn)
	if err != nil {
		slog.Error("failed to read the test database's config", "error", err)
		return 1
	}
	pool, err := dialect.Connect(ctx)
	if err != nil {
		slog.Error("failed to connect to the test database", "error", err)
		return 1
	}
	err = pool.Migrate(ctx)
	_ = pool.Close(ctx)
	if err != nil {
		slog.Error("failed to migrate the test database", "error", err)
		return 1
	}
	testDSN = dsn
	return m.Run()
}

func migratedDSN(t *testing.T) (string, *pgxpool.Pool) {
	t.Helper()
	admin, err := pgxpool.New(context.Background(), testDSN)
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	return testDSN, admin
}

// TestControlPlaneDatabaseOnTheServersSchema: the control plane's migrate
// runs on the server's own registry, again on every deploy; a cell then reads
// placement, entries and the heartbeat from it.
func TestControlPlaneDatabaseOnTheServersSchema(t *testing.T) {
	ctx := context.Background()
	dsn, admin := migratedDSN(t)
	newID, heldID := "proj_cellpg_new", "proj_cellpg_held"
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM zitadel_nextgen.project_registry WHERE project_id IN ($1, $2)`, newID, heldID)
	})

	cp := Config{Cells: []string{"eu1", "us1"}, Directory: dsn}
	require.NoError(t, migrate(ctx, cp))
	require.NoError(t, migrate(ctx, cp), "migrate runs again on every deploy")

	dir := &Directory{dsn: dsn}
	require.NoError(t, dir.beat(ctx))

	p := newPlatform(Config{Self: "us1", PlatformDSN: dsn, PlatformPrimaryDSN: dsn})
	p.probeLoop.Do(func() {})
	st := p.probe(ctx)
	assert.True(t, st.replicaOK)
	assert.True(t, st.primaryOK)
	assert.False(t, p.Source(ctx).Primary)

	_, found, err := p.placement(ctx, "proj_cellpg_unknown")
	require.NoError(t, err)
	assert.False(t, found)
	assert.False(t, p.confirm.allow("placement:proj_cellpg_unknown", time.Now()), "the primary's no is remembered briefly")

	_, err = admin.Exec(ctx, `INSERT INTO zitadel_nextgen.project_registry (project_id, name, cell, jurisdiction) VALUES ($1, 'New', 'us1', 'US')`, newID)
	require.NoError(t, err)
	pl, found, err := p.placement(ctx, newID)
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "us1", pl.Cell)
	assert.Equal(t, "US", pl.Jurisdiction)

	_, err = admin.Exec(ctx, `INSERT INTO zitadel_nextgen.project_registry (project_id, name, cell, state) VALUES ($1, 'Held', 'us1', 'abandoning')`, heldID)
	require.NoError(t, err)
	active, err := p.entryActive(ctx, newID)
	require.NoError(t, err)
	assert.True(t, active)
	active, err = p.entryActive(ctx, heldID)
	require.NoError(t, err)
	assert.False(t, active, "an abandoning entry is not active")
	_, found, err = p.placement(ctx, heldID)
	require.NoError(t, err)
	assert.False(t, found, "nothing routes to an entry that is not active")

	var source string
	require.NoError(t, admin.QueryRow(ctx, `SELECT source FROM zitadel_nextgen.cell_platform_heartbeat`).Scan(&source))
	assert.Equal(t, "app", source, "without pg_cron the control plane beats")
	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_epoch SET epoch = epoch + 1, at = now() WHERE id`)
	require.NoError(t, err)
	p.probe(ctx)
	epoch, err := p.EpochAt(ctx)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), epoch, time.Minute, "a raised epoch reaches the cell")
}

// TestAColdCellReadsTheEpochWhereItReadsCredentials: an instance that has
// read no epoch yet, its copy unreachable, reads the epoch on the primary,
// where it reads credentials then; with neither readable there is no epoch.
func TestAColdCellReadsTheEpochWhereItReadsCredentials(t *testing.T) {
	ctx := context.Background()
	dsn, admin := migratedDSN(t)
	require.NoError(t, migrate(ctx, Config{Cells: []string{"us1"}, Directory: dsn}))
	_, err := admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_epoch SET epoch = epoch + 1, at = now() WHERE id`)
	require.NoError(t, err)
	const unreachable = "postgres://nobody@127.0.0.1:1/none?connect_timeout=1"

	p := newPlatform(Config{Self: "us1", PlatformDSN: unreachable, PlatformPrimaryDSN: dsn})
	p.probeLoop.Do(func() {})
	assert.True(t, p.Source(ctx).Primary, "credentials are read on the primary")
	epoch, err := p.EpochAt(ctx)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), epoch, time.Minute)

	down := newPlatform(Config{Self: "us1", PlatformDSN: unreachable, PlatformPrimaryDSN: unreachable})
	down.probeLoop.Do(func() {})
	_, err = down.EpochAt(ctx)
	assert.ErrorIs(t, err, ErrPlatformUnavailable())

}

// TestOutboxQueuesDurablyAndSendsEachEventOnce: a cell's queue keeps what it
// could not hand over, hands it over in batches, in the order queued, once
// the control plane takes it, and keeps nothing it handed over.
func TestOutboxQueuesDurablyAndSendsEachEventOnce(t *testing.T) {
	ctx := context.Background()
	dsn, admin := migratedDSN(t)
	cfg := Config{Self: "eu1", Directory: dsn}
	require.NoError(t, migrate(ctx, cfg))
	require.NoError(t, migrate(ctx, cfg), "migrate runs again on every deploy")
	_, err := admin.Exec(ctx, `TRUNCATE zitadel_nextgen.cell_event_outbox`)
	require.NoError(t, err)

	var (
		mu      sync.Mutex
		fail    = true
		batches [][]QueuedEvent
	)
	o := newOutbox(cfg)
	o.send = func(_ context.Context, _ Config, events []QueuedEvent) error {
		mu.Lock()
		defer mu.Unlock()
		if fail {
			return errors.New("the control plane is not there")
		}
		batches = append(batches, events)
		return nil
	}
	t.Cleanup(func() {
		if pool, err := o.db(context.Background()); err == nil {
			pool.Close()
		}
	})
	queued := func() int {
		var n int
		require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM zitadel_nextgen.cell_event_outbox`).Scan(&n))
		return n
	}

	assert.Error(t, o.Queue(ctx, []json.RawMessage{json.RawMessage(`{"id":"evt_a"}`), json.RawMessage(`not json`)}))
	assert.Zero(t, queued(), "a queue takes all events or none")

	total := eventsBatch + 5
	events := make([]json.RawMessage, total)
	for i := range events {
		events[i] = json.RawMessage(fmt.Sprintf(`{"id":"evt_%04d"}`, i))
	}
	require.NoError(t, o.Queue(ctx, events))
	assert.Equal(t, total, queued(), "durable before the answer leaves")
	o.drain(ctx) // the control plane is down: nothing is lost
	assert.Equal(t, total, queued())

	mu.Lock()
	fail = false
	mu.Unlock()
	require.Eventually(t, func() bool {
		o.drain(ctx)
		return queued() == 0
	}, 10*time.Second, 20*time.Millisecond, "the queue drains once the control plane takes it")

	mu.Lock()
	defer mu.Unlock()
	var ids []string
	for _, b := range batches {
		assert.LessOrEqual(t, len(b), eventsBatch)
		for _, e := range b {
			var ev struct {
				ID string `json:"id"`
			}
			require.NoError(t, json.Unmarshal(e.Event, &ev))
			ids = append(ids, ev.ID)
			assert.GreaterOrEqual(t, e.WaitedMs, int64(0))
		}
	}
	require.Len(t, ids, total, "each event once")
	for i, id := range ids {
		assert.Equal(t, fmt.Sprintf("evt_%04d", i), id, "in the order queued")
	}
}

// TestARequestThatWentAwayDoesNotHideAPlacement: a request cancelled while
// its project is placed leaves the placement for the next one, not its own
// cancellation for placementRetry.
func TestARequestThatWentAwayDoesNotHideAPlacement(t *testing.T) {
	ctx := context.Background()
	dsn, admin := migratedDSN(t)
	const id = "proj_cellpg_cancelled"
	_, err := admin.Exec(ctx, `INSERT INTO zitadel_nextgen.project_registry (project_id, name, cell, jurisdiction) VALUES ($1, 'Cancelled', 'us1', 'US')`, id)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM zitadel_nextgen.project_registry WHERE project_id = $1`, id)
	})
	p := newPlatform(Config{Self: "us1", PlatformDSN: dsn, PlatformPrimaryDSN: dsn})
	p.probeLoop.Do(func() {})
	p.state.Store(&platformState{replicaOK: true, primaryOK: true, primaryKnown: true, probedAt: time.Now()})

	gone, cancel := context.WithCancel(ctx)
	cancel()
	_, _, _ = p.placement(gone, id)

	pl, found, err := p.placement(ctx, id)
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, "us1", pl.Cell)
}

// TestACellServesItsOwnProjectsWhileTheDirectoryCannotBeRead: with neither
// of the control plane's databases readable, an instance that never placed
// a project serves it when the cell's own database holds it, and answers
// 503 for one it does not hold.
func TestACellServesItsOwnProjectsWhileTheDirectoryCannotBeRead(t *testing.T) {
	ctx := context.Background()
	dsn, admin := migratedDSN(t)
	const id = "proj_cellpg_own"
	_, err := admin.Exec(ctx, `INSERT INTO zitadel_nextgen.project_registry (project_id, name) VALUES ($1, 'Own')`, id)
	require.NoError(t, err)
	_, err = admin.Exec(ctx, `INSERT INTO zitadel_nextgen.projects (id, name) VALUES ($1, 'Own')`, id)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM zitadel_nextgen.project_registry WHERE project_id = $1`, id)
	})
	const unreachable = "postgres://nobody@127.0.0.1:1/none?connect_timeout=1"
	rt := New(Config{Self: "us1", PlatformDSN: unreachable, PlatformPrimaryDSN: unreachable, Directory: dsn, Secret: []byte("s")})
	h := rt.Wrap(servedHere)

	took, code := serveTimed(h, "/oauth/"+id+"/authorize")
	assert.Equal(t, http.StatusOK, code)
	assert.Less(t, took, 2*platformReadTimeout+500*time.Millisecond)
	_, code = serveTimed(h, "/oauth/proj_cellpg_elsewhere/authorize")
	assert.Equal(t, http.StatusServiceUnavailable, code)
}

// TestACopysMissStandsWhileThePrimaryHangs: the copy names no cell for a
// project and the primary, asked to confirm, hangs: the copy's answer stands,
// and it is kept, so a second Placement within the window reads neither
// database (a row added meanwhile is not seen).
func TestACopysMissStandsWhileThePrimaryHangs(t *testing.T) {
	ctx := context.Background()
	dsn, admin := migratedDSN(t)
	id := "proj_cellpg_missing"
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM zitadel_nextgen.project_registry WHERE project_id = $1`, id)
	})
	p := newPlatform(Config{Self: "us1", PlatformDSN: dsn, PlatformPrimaryDSN: hungDSN(t)})
	p.probeLoop.Do(func() {})
	p.state.Store(&platformState{replicaOK: true, primaryOK: true, primaryKnown: true, probedAt: time.Now()})

	_, found, err := p.placement(ctx, id)
	require.NoError(t, err, "the copy's answer stands")
	assert.False(t, found)
	_, err = admin.Exec(ctx, `INSERT INTO zitadel_nextgen.project_registry (project_id, name, cell, jurisdiction) VALUES ($1, 'Late', 'us1', 'US')`, id)
	require.NoError(t, err)
	_, found, err = p.placement(ctx, id)
	require.NoError(t, err)
	assert.False(t, found, "kept: not read again")
}
