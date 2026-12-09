package cell

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// platformAt is a Platform whose last probe found st, just now.
func platformAt(st platformState) *Platform {
	p := newPlatform(Config{Self: "us1"})
	st.probedAt = time.Now()
	p.state.Store(&st)
	p.probeLoop.Do(func() {}) // no background probe in a unit test
	p.primaryState.Store(&primaryProbe{probedAt: time.Now().Add(time.Hour)})
	return p
}

// TestPlatformLagComesFromTheDatabaseBeat: with the database writing the
// heartbeat, the copy's own age of it is the lag; with the app writing it
// (it stops while the control plane sleeps), the primary's row minus the
// copy's; without the primary that is unknown, which neither switches nor
// fails closed.
func TestPlatformLagComesFromTheDatabaseBeat(t *testing.T) {
	now := time.Now()
	up := &primaryProbe{probedAt: now, heartbeatRead: heartbeatRead{at: now}}

	var st platformState
	st.fold(heartbeatRead{dbBeat: true, ageMs: 8000, at: now.Add(-8 * time.Second)}, nil)
	assert.Equal(t, int64(8000), st.staleMs, "a database beat needs no primary")
	assert.False(t, st.primaryOK)

	st = platformState{}
	st.fold(heartbeatRead{ageMs: 218000, at: now.Add(-200 * time.Millisecond)}, up)
	assert.Equal(t, int64(200), st.staleMs, "an idle control plane's old app beat is no lag")
	assert.True(t, st.primaryOK)

	st = platformState{}
	st.fold(heartbeatRead{ageMs: 90000, at: now.Add(-90 * time.Second)}, nil)
	assert.Equal(t, int64(-1), st.staleMs)
	src := platformAt(st).Source(context.Background())
	assert.False(t, src.Primary)
	assert.False(t, src.FailClosed, "an unknown lag does not fail closed")

	old := &primaryProbe{probedAt: now.Add(-time.Minute), heartbeatRead: heartbeatRead{at: now}}
	st = platformState{}
	st.fold(heartbeatRead{dbBeat: true, ageMs: 130_000}, old)
	assert.False(t, st.primaryOK, "a primary probe from before a freeze says nothing")
	src = platformAt(st).Source(context.Background())
	assert.True(t, src.Primary, "a copy behind is not trusted before the primary's state is known")
	assert.False(t, src.FailClosed)

	st = platformState{}
	st.fold(heartbeatRead{err: assert.AnError}, up)
	assert.Equal(t, int64(-1), st.staleMs, "an unreachable copy has no lag to tell")
	src = platformAt(st).Source(context.Background())
	assert.True(t, src.Primary, "an unreachable copy sends reads to the primary at once")
	assert.False(t, src.CopyOK)
}

// TestPlatformSourceFollowsTheFuse: the copy while it keeps up, the primary
// while the copy is behind or down, and closed only when neither can be
// trusted. A copy a switchover left without new data for 93 s (the third
// region in an Aurora Global Database drill) is still used while the primary
// moves; one past the bound is not.
func TestPlatformSourceFollowsTheFuse(t *testing.T) {
	ctx := context.Background()
	cases := map[string]struct {
		st                  platformState
		primary, failClosed bool
	}{
		"copy keeps up":              {st: platformState{replicaOK: true, primaryOK: true, staleMs: 300}},
		"copy behind":                {st: platformState{replicaOK: true, primaryOK: true, staleMs: 6000}, primary: true},
		"copy down":                  {st: platformState{primaryOK: true, staleMs: -1}, primary: true},
		"primary down, copy recent":  {st: platformState{replicaOK: true, primaryKnown: true, staleMs: 10_000}},
		"primary moving, copy 93 s":  {st: platformState{replicaOK: true, primaryKnown: true, staleMs: 93_000}},
		"primary down, copy old":     {st: platformState{replicaOK: true, primaryKnown: true, staleMs: 121_000}, failClosed: true},
		"both down":                  {st: platformState{primaryKnown: true, staleMs: -1}, failClosed: true},
		"copy down, primary unknown": {st: platformState{staleMs: -1}, primary: true},
		"lag unknown, primary blip":  {st: platformState{replicaOK: true, primaryKnown: true, staleMs: -1, primaryDownFor: 10 * time.Second}},
		"lag unknown, primary gone":  {st: platformState{replicaOK: true, primaryKnown: true, staleMs: -1, primaryDownFor: 130 * time.Second}, failClosed: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			src := platformAt(c.st).Source(ctx)
			assert.Equal(t, c.primary, src.Primary, "primary")
			assert.Equal(t, c.failClosed, src.FailClosed, "fail closed")
		})
	}
}

// TestPlatformReadsThePrimaryWhileItsStateIsUnknown: a cold instance (no
// primary probe yet) or a thawed one (its last probe from before the
// freeze) does not take a copy a minute behind on trust until the
// background probe lands, nor fail closed on a copy it cannot read: the
// primary decides, as the 5 s switch says.
func TestPlatformReadsThePrimaryWhileItsStateIsUnknown(t *testing.T) {
	now := time.Now()
	for name, primary := range map[string]*primaryProbe{
		"cold":   nil,
		"thawed": {probedAt: now.Add(-3 * time.Minute), heartbeatRead: heartbeatRead{at: now.Add(-3 * time.Minute), dbBeat: true}},
	} {
		var st platformState
		st.fold(heartbeatRead{dbBeat: true, ageMs: 60_000}, primary)
		src := platformAt(st).Source(context.Background())
		assert.True(t, src.Primary, name)
		assert.False(t, src.FailClosed, name)

		st = platformState{}
		st.fold(heartbeatRead{dbBeat: true, ageMs: 300}, primary)
		assert.False(t, platformAt(st).Source(context.Background()).Primary, name+": a copy that keeps up is read")

		// A copy that cannot be read sends reads to the primary as well,
		// rather than failing closed until the primary's probe lands.
		st = platformState{}
		st.fold(heartbeatRead{err: assert.AnError}, primary)
		src = platformAt(st).Source(context.Background())
		assert.True(t, src.Primary, name+": copy down")
		assert.False(t, src.FailClosed, name+": copy down")
	}
}

// TestPlatformFailClosedAfterIsConfigurable: the bound comes from
// NEXTGEN_CELL_PLATFORM_FAIL_CLOSED_AFTER, and a value that is no positive
// duration keeps the default.
func TestPlatformFailClosedAfterIsConfigurable(t *testing.T) {
	assert.Equal(t, DefaultPlatformFailClosedAfter, platformFailClosedAfter(""))
	assert.Equal(t, 3*time.Minute, platformFailClosedAfter(" 3m "))
	assert.Equal(t, DefaultPlatformFailClosedAfter, platformFailClosedAfter("soon"))
	assert.Equal(t, DefaultPlatformFailClosedAfter, platformFailClosedAfter("-5s"))

	st := platformState{replicaOK: true, primaryKnown: true, staleMs: 61_000}
	assert.True(t, st.source(time.Minute).FailClosed)
	assert.False(t, st.source(2*time.Minute).FailClosed)
}

// TestConfirmerRemembersNegativesAndKeepsItsRate: a key the primary refused
// is not asked again within confirmNegativeTTL, and no key past the rate.
func TestConfirmerRemembersNegativesAndKeepsItsRate(t *testing.T) {
	var c confirmer
	now := time.Now()
	require.True(t, c.allow("a", now))
	c.negative("a", now)
	assert.False(t, c.allow("a", now.Add(time.Second)), "refused a moment ago")
	assert.True(t, c.allow("a", now.Add(confirmNegativeTTL+time.Millisecond)), "asked again once the negative ends")

	var burst confirmer
	allowed := 0
	for i := range 100 {
		if burst.allow(string(rune('a'+i)), now) {
			allowed++
		}
	}
	assert.Equal(t, int(confirmBurst), allowed, "a burst stops at the bucket")
	assert.True(t, burst.allow("later", now.Add(time.Second)), "the bucket refills")
}

// TestPlatformRemoteConfirmsADenialOnThePrimary: the copy's "no" to a Check
// is asked once more on the primary; a "no" the primary repeats is not asked
// again for a while; a platform operator's "no" is never confirmed.
func TestPlatformRemoteConfirmsADenialOnThePrimary(t *testing.T) {
	ctx := context.Background()
	primaryAllows := true
	var readerCalls, primaryCalls int
	pr := &PlatformRemote{
		platform: platformAt(platformState{replicaOK: true, primaryOK: true}),
		reader: func(context.Context, CheckQuestion) (CheckAnswer, error) {
			readerCalls++
			return CheckAnswer{}, nil
		},
		primary: func(context.Context, CheckQuestion) (CheckAnswer, error) {
			primaryCalls++
			return CheckAnswer{Allowed: primaryAllows}, nil
		},
	}
	params := domain.AuthzCheckParams{ProjectID: "proj_1", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "usr_1", ObjectType: "project", Relation: "viewer"}

	allowed, _, err := pr.CheckAuthz(ctx, params)
	require.NoError(t, err)
	assert.True(t, allowed, "a grant the copy has not caught up on counts")
	assert.Equal(t, 1, primaryCalls)

	primaryAllows = false
	params.PrincipalID = "usr_2"
	allowed, _, _ = pr.CheckAuthz(ctx, params)
	assert.False(t, allowed)
	allowed, _, _ = pr.CheckAuthz(ctx, params)
	assert.False(t, allowed)
	assert.Equal(t, 2, primaryCalls, "a confirmed denial is not asked again at once")

	_, err = pr.CheckPlatformOperator(ctx, domain.AuthzPlatformCheckParams{UserID: "usr_1", PlatformProjectID: "proj_p"})
	require.NoError(t, err)
	assert.Equal(t, 2, primaryCalls, "a platform operator's no is not confirmed")
	assert.Equal(t, 4, readerCalls)

	// A denial the primary cannot confirm (its writer moving) is no denial:
	// 503, which clients retry, not 403.
	failing := &PlatformRemote{
		platform: platformAt(platformState{replicaOK: true, primaryOK: true}),
		reader:   func(context.Context, CheckQuestion) (CheckAnswer, error) { return CheckAnswer{}, nil },
		primary: func(context.Context, CheckQuestion) (CheckAnswer, error) {
			return CheckAnswer{}, assert.AnError
		},
	}
	params.PrincipalID = "usr_3"
	_, _, err = failing.CheckAuthz(ctx, params)
	assert.ErrorIs(t, err, domain.ErrUnavailable())

	// A copy that cannot be read is skipped for the primary.
	var asked int
	restarting := &PlatformRemote{
		platform: platformAt(platformState{replicaOK: true, primaryOK: true}),
		reader:   func(context.Context, CheckQuestion) (CheckAnswer, error) { return CheckAnswer{}, assert.AnError },
		primary: func(context.Context, CheckQuestion) (CheckAnswer, error) {
			asked++
			return CheckAnswer{Allowed: true}, nil
		},
	}
	allowed, err = restarting.CheckPlatformOperator(ctx, domain.AuthzPlatformCheckParams{UserID: "usr_1", PlatformProjectID: "proj_p"})
	require.NoError(t, err)
	assert.True(t, allowed)
	assert.Equal(t, 1, asked)

	// A primary the probe found down is not asked, and a copy that cannot be
	// read spends the same budget of second looks as a denial.
	asked = 0
	restarting.platform = platformAt(platformState{replicaOK: true, primaryKnown: true})
	_, err = restarting.CheckPlatformOperator(ctx, domain.AuthzPlatformCheckParams{UserID: "usr_1", PlatformProjectID: "proj_p"})
	assert.ErrorIs(t, err, domain.ErrUnavailable())
	pr.platform = platformAt(platformState{replicaOK: true, primaryKnown: true})
	params.PrincipalID = "usr_4"
	_, _, err = pr.CheckAuthz(ctx, params)
	assert.ErrorIs(t, err, domain.ErrUnavailable(), "a denial the primary cannot be asked about is 503, not 403")
	restarting.platform = platformAt(platformState{replicaOK: true, primaryOK: true})
	for range int(confirmBurst) + 1 {
		_, err = restarting.CheckPlatformOperator(ctx, domain.AuthzPlatformCheckParams{UserID: "usr_1", PlatformProjectID: "proj_p"})
	}
	assert.ErrorIs(t, err, domain.ErrUnavailable())
	assert.Equal(t, int(confirmBurst), asked, "past the budget the primary is not asked")

	pr.platform = platformAt(platformState{primaryKnown: true, staleMs: 1 << 40})
	_, _, err = pr.CheckAuthz(ctx, params)
	assert.ErrorIs(t, err, domain.ErrUnavailable(), "neither database: fail closed")
}

// TestCellProjectIsThePathPrefix: the project a path names is
// /projects/{id}/...; the platform's own surface names none. Which of a
// project's operations the control plane serves is the method's and the
// spec's (controlPlaneServes), not the path's alone.
func TestCellProjectIsThePathPrefix(t *testing.T) {
	for rest, want := range map[string]string{
		"/projects/proj_1/applications":           "proj_1",
		"/projects/proj_1/deployments/x":          "proj_1",
		"/projects/proj_1/users/me":               "proj_1",
		"/projects/proj_1":                        "",
		"/projects/proj_1/members":                "proj_1",
		"/projects/proj_1/role_assignments/query": "proj_1",
		"/platform/me/projects":                   "",
		"/projects/not-a-project/users":           "",
	} {
		got, ok := cellProjectOf(rest)
		assert.Equal(t, want != "", ok, rest)
		assert.Equal(t, want, got, rest)
	}
	assert.True(t, isPlatformPath("/api/v1/platform/me"))
	assert.False(t, isPlatformPath("/api/v1/projects"))
	assert.False(t, isPlatformPath("/api/v1/platformx"))
	assert.False(t, isPlatformPath("/api/v1/projects/proj_1/users"))
}

// TestPlatformReadsTheCopyAndConfirmsOnThePrimary runs against Postgres
// (ZITADEL_TEST_POSTGRES_URL): one database stands in for the control
// plane's primary and its copy. The control plane's migrate makes the
// heartbeat, epoch and read views; a probe sees both up and the copy level;
// a miss is confirmed on the primary and its no remembered briefly.
func TestPlatformReadsTheCopyAndConfirmsOnThePrimary(t *testing.T) {
	dsn := os.Getenv("ZITADEL_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("ZITADEL_TEST_POSTGRES_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	// Closed after the cleanup below (cleanups run last first): the views
	// would block the other tests' drops.
	t.Cleanup(admin.Close)
	drop := `DROP SCHEMA IF EXISTS cp_read_v1 CASCADE;
		DROP TABLE IF EXISTS zitadel_nextgen.cell_directory, zitadel_nextgen.cell_directory_head,
		zitadel_nextgen.cell_platform_heartbeat, zitadel_nextgen.cell_platform_epoch;
		DROP SEQUENCE IF EXISTS zitadel_nextgen.cell_directory_seq`
	_, err = admin.Exec(ctx, `CREATE SCHEMA IF NOT EXISTS zitadel_nextgen; `+drop)
	require.NoError(t, err)
	// The registry is the server's own table (its migrations make it); this
	// database stands in with the columns the directory reads, unless the
	// server's migrations ran here.
	_, err = admin.Exec(ctx, `CREATE TABLE IF NOT EXISTS zitadel_nextgen.project_registry (
		project_id TEXT PRIMARY KEY, name TEXT NOT NULL, origins JSONB NOT NULL DEFAULT '[]',
		cell TEXT NOT NULL DEFAULT '', jurisdiction TEXT NOT NULL DEFAULT '', edge_cache TEXT NOT NULL DEFAULT 'jurisdiction',
		state TEXT NOT NULL DEFAULT 'active', created_by TEXT,
		created_at TIMESTAMPTZ NOT NULL DEFAULT now(), updated_at TIMESTAMPTZ NOT NULL DEFAULT now())`)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(context.Background(), `DELETE FROM zitadel_nextgen.project_registry WHERE project_id IN ('proj_new', 'proj_held')`)
	})
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), drop) })

	cp := Config{Cells: []string{"eu1", "us1"}, Directory: dsn}
	require.NoError(t, migrate(ctx, cp))
	require.NoError(t, migrate(ctx, cp), "migrate runs again on every deploy")
	var views int
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM pg_views WHERE schemaname = 'cp_read_v1' AND viewname = 'project_registry'`).Scan(&views))
	assert.Equal(t, 1, views, "the read contract covers the registry")
	require.NoError(t, beforeMigrate(ctx, cp))
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM pg_views WHERE schemaname = 'cp_read_v1'`).Scan(&views))
	assert.Zero(t, views, "no view holds a column a migration changes")
	require.NoError(t, migrate(ctx, cp))

	dir := &Directory{dsn: dsn}
	require.NoError(t, dir.beat(ctx))

	p := newPlatform(Config{Self: "us1", PlatformDSN: dsn, PlatformPrimaryDSN: dsn})
	p.probeLoop.Do(func() {})
	st := p.probe(ctx)
	assert.True(t, st.replicaOK)
	assert.True(t, st.primaryOK)
	assert.Zero(t, st.staleMs)
	assert.False(t, p.Source(ctx).Primary)

	_, found, err := p.Placement(ctx, "proj_unknown")
	require.NoError(t, err)
	assert.False(t, found)
	assert.False(t, p.confirm.allow("placement:proj_unknown", time.Now()), "the primary's no is remembered briefly")

	_, err = admin.Exec(ctx, `INSERT INTO zitadel_nextgen.project_registry (project_id, name, cell, jurisdiction) VALUES ('proj_new', 'New', 'us1', 'US')`)
	require.NoError(t, err)
	// A project no cell held is remembered briefly; a fresh reader finds it.
	p.plMu.Lock()
	delete(p.pl, "proj_new")
	p.plMu.Unlock()
	pl, found, err := p.Placement(ctx, "proj_new")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "us1", pl.Cell)
	assert.Equal(t, "US", pl.Jurisdiction)

	// An abandon removes only what the control plane never activated.
	_, err = admin.Exec(ctx, `INSERT INTO zitadel_nextgen.project_registry (project_id, name, cell, state) VALUES ('proj_held', 'Held', 'us1', 'abandoning')`)
	require.NoError(t, err)
	active, err := p.entryActive(ctx, "proj_new")
	require.NoError(t, err)
	assert.True(t, active)
	active, err = p.entryActive(ctx, "proj_held")
	require.NoError(t, err)
	assert.False(t, active, "an abandoning entry is not active")
	_, found, err = p.Placement(ctx, "proj_held")
	require.NoError(t, err)
	assert.False(t, found, "nothing routes to an entry that is not active")

	// Without pg_cron the control plane beats; a row the database beats is
	// left to it, and the copy's age of that row is the lag.
	var source string
	require.NoError(t, admin.QueryRow(ctx, `SELECT source FROM zitadel_nextgen.cell_platform_heartbeat`).Scan(&source))
	assert.Equal(t, "app", source)
	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_heartbeat SET source = 'db', at = clock_timestamp() - interval '1 second'`)
	require.NoError(t, err)
	require.NoError(t, dir.beat(ctx))
	st = p.probeReplica(ctx)
	assert.True(t, st.dbBeat)
	assert.GreaterOrEqual(t, st.staleMs, int64(1000), "the app writer leaves a running database beat alone")
	// A database beat that stopped is kept fresh by the control plane.
	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_heartbeat SET at = clock_timestamp() - interval '8 seconds'`)
	require.NoError(t, err)
	require.NoError(t, dir.beat(ctx))
	st = p.probeReplica(ctx)
	assert.True(t, st.dbBeat)
	assert.Less(t, st.staleMs, int64(1500), "the app writer takes over a stopped database beat")
	// Taken over, the beat keeps the copy well below the switch to the
	// primary, with room for the copy's own lag.
	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_heartbeat SET at = clock_timestamp() - interval '1 second'`)
	require.NoError(t, err)
	beating, stop := context.WithCancel(ctx)
	startHeartbeat(beating, Config{Cells: []string{"us1"}, s: &shared{dir: dir}})
	var maxStale int64
	for deadline := time.Now().Add(6 * time.Second); time.Now().Before(deadline); time.Sleep(250 * time.Millisecond) {
		maxStale = max(maxStale, p.probeReplica(ctx).staleMs)
	}
	stop()
	assert.Less(t, maxStale, int64(3500), "a database beat that stopped makes no copy look behind")
	require.NoError(t, migrate(ctx, cp))
	require.NoError(t, admin.QueryRow(ctx, `SELECT source FROM zitadel_nextgen.cell_platform_heartbeat`).Scan(&source))
	assert.Equal(t, "app", source, "migrate without pg_cron hands the beat back to the app")

	epoch, err := dir.EpochAt(ctx)
	require.NoError(t, err)
	assert.Zero(t, epoch.Unix(), "an epoch never raised is the start of time")
	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_epoch SET epoch = epoch + 1, at = now() WHERE id`)
	require.NoError(t, err)
	st = p.probe(ctx)
	assert.WithinDuration(t, time.Now(), st.epochAt, time.Minute, "a raised epoch reaches the cell")
	time.Sleep(probeFresh)
	epoch, err = dir.EpochAt(ctx)
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now(), epoch, time.Minute, "and the control plane")
}

// The start log names the platform databases by host, never with their
// credentials.
func TestDSNHostKeepsCredentialsOut(t *testing.T) {
	assert.Equal(t, "db.example:5432", dsnHost("postgres://cell_reader:s3cret@db.example:5432/postgres?sslmode=require"))
	assert.Equal(t, "", dsnHost(""))
	assert.NotContains(t, dsnHost("host=db.example user=u password=s3cret"), "s3cret")
}

// TestThePlatformProjectIsPlacedWithoutAskingADatabase: the control plane's
// own project is in no cell and no directory, so its placement is no read on
// either database, and above all no second look at a primary in another
// region.
func TestThePlatformProjectIsPlacedWithoutAskingADatabase(t *testing.T) {
	p := newPlatform(Config{Self: "us1", PlatformDSN: "postgres://nowhere.invalid/cp", PlatformPrimaryDSN: "postgres://nowhere.invalid/cp"})
	p.probeLoop.Do(func() {})
	p.primaryState.Store(&primaryProbe{probedAt: time.Now().Add(time.Hour)})
	p.state.Store(&platformState{replicaOK: true, primaryOK: true, probedAt: time.Now().Add(time.Hour)})
	pl, found, err := p.Placement(context.Background(), domain.PlatformProjectID)
	require.NoError(t, err)
	assert.False(t, found)
	assert.Equal(t, Placement{}, pl)
	assert.True(t, p.confirm.allow("placement:"+domain.PlatformProjectID, time.Now()), "no second look was spent")
}
