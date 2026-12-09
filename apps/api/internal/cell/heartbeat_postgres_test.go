//go:build postgres_integration

package cell

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestTheControlPlaneTakesOverAStoppedDatabaseBeat: a running database beat
// is left alone; one that stopped is taken over before a copy looks behind
// enough to switch reads to the primary; migrate without pg_cron hands the
// beat back to the app.
func TestTheControlPlaneTakesOverAStoppedDatabaseBeat(t *testing.T) {
	ctx := context.Background()
	dsn, admin := migratedDSN(t)
	cp := Config{Cells: []string{"eu1", "us1"}, Directory: dsn}
	require.NoError(t, migrate(ctx, cp))
	dir := &Directory{dsn: dsn}
	p := newPlatform(Config{Self: "us1", PlatformDSN: dsn, PlatformPrimaryDSN: dsn})
	p.probeLoop.Do(func() {})
	require.NoError(t, dir.beat(ctx))

	_, err := admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_heartbeat SET source = 'db', at = clock_timestamp() - interval '1 second'`)
	require.NoError(t, err)
	require.NoError(t, dir.beat(ctx))
	st := p.probeReplica(ctx)
	assert.True(t, st.dbBeat)
	assert.GreaterOrEqual(t, st.staleMs, int64(1000), "the app writer leaves a running database beat alone")

	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_heartbeat SET at = clock_timestamp() - interval '8 seconds'`)
	require.NoError(t, err)
	require.NoError(t, dir.beat(ctx))
	st = p.probeReplica(ctx)
	assert.True(t, st.dbBeat)
	assert.Less(t, st.staleMs, int64(1500), "the app writer takes over a stopped database beat")

	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_heartbeat SET at = clock_timestamp() - interval '1 second'`)
	require.NoError(t, err)
	beating, stop := context.WithCancel(ctx)
	(&Runtime{cfg: Config{Cells: []string{"us1"}, s: &shared{dir: dir}}}).StartHeartbeat(beating)
	var maxStale int64
	for deadline := time.Now().Add(6 * time.Second); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		maxStale = max(maxStale, p.probeReplica(ctx).staleMs)
	}
	stop()
	assert.Less(t, maxStale, int64(3500), "a database beat that stopped makes no copy look behind")

	require.NoError(t, migrate(ctx, cp))
	var source string
	require.NoError(t, admin.QueryRow(ctx, `SELECT source FROM zitadel_nextgen.cell_platform_heartbeat`).Scan(&source))
	assert.Equal(t, "app", source, "migrate without pg_cron hands the beat back to the app")
}
