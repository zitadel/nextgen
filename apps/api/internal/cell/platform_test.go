package cell

import (
	"context"
	"net/http"
	"net/http/httptest"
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
	assert.True(t, platformAt(st).Source(context.Background()).FailClosed)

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
		"copy keeps up":             {st: platformState{replicaOK: true, primaryOK: true, staleMs: 300}},
		"copy behind":               {st: platformState{replicaOK: true, primaryOK: true, staleMs: 6000}, primary: true},
		"copy down":                 {st: platformState{primaryOK: true, staleMs: -1}, primary: true},
		"primary down, copy recent": {st: platformState{replicaOK: true, staleMs: 10_000}},
		"primary moving, copy 93 s": {st: platformState{replicaOK: true, staleMs: 93_000}},
		"primary down, copy old":    {st: platformState{replicaOK: true, staleMs: 121_000}, failClosed: true},
		"both down":                 {st: platformState{staleMs: -1}, failClosed: true},
		"lag unknown, primary blip": {st: platformState{replicaOK: true, staleMs: -1, primaryDownFor: 10 * time.Second}},
		"lag unknown, primary gone": {st: platformState{replicaOK: true, staleMs: -1, primaryDownFor: 130 * time.Second}, failClosed: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			src := platformAt(c.st).Source(ctx)
			assert.Equal(t, c.primary, src.Primary, "primary")
			assert.Equal(t, c.failClosed, src.FailClosed, "fail closed")
		})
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

	st := platformState{replicaOK: true, staleMs: 61_000}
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

	pr.platform = platformAt(platformState{staleMs: 1 << 40})
	_, _, err = pr.CheckAuthz(ctx, params)
	assert.ErrorIs(t, err, domain.ErrUnavailable(), "neither database: fail closed")
}

// TestControlPlaneServesWhatItWouldNotForward: a cell in the global control
// plane mode relays to the control plane exactly what the control plane
// answers itself.
func TestControlPlaneServesWhatItWouldNotForward(t *testing.T) {
	for path, want := range map[string]bool{
		"/api/v1/projects/proj_1/members":       true,
		"/api/v1/projects/proj_1/claim":         true,
		"/api/v1/projects/proj_1/applications":  false,
		"/api/v1/projects/proj_1/deployments/x": false,
		"/api/v1/teams":                         false,
		// The query form: the console names the project by ?project_id=
		// and reaches the nearest cell. What the control plane keeps itself
		// goes there; the project's own data stays with the cell.
		"/api/v1/grants/query?project_id=proj_1":         true,
		"/api/v1/grants/grant_1?project_id=proj_1":       true,
		"/api/v1/invitations?project_id=proj_1":          true,
		"/api/v1/search?project_id=proj_1":               true,
		"/api/v1/users/me?project_id=proj_1":             true,
		"/api/v1/users/me/projects?project_id=proj_1":    true,
		"/api/v1/platform/residencies?project_id=proj_1": true,
		"/api/v1/deployments?project_id=proj_1":          false,
		"/api/v1/users/user_1?project_id=proj_1":         false,
		"/api/v1/teams/query?project_id=proj_1":          false,
		"/api/v1/grants/query":                           false,
	} {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		assert.Equal(t, want, controlPlaneServes(r), path)
	}
}

// TestPlatformRouteCookieIsSetOnce: set when the request lacks it, left
// alone when it carries it; the control plane sets it only for someone
// signed in, so a public answer carries no cookie a cache would keep.
func TestPlatformRouteCookieIsSetOnce(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/api/v1/teams", nil)
	w := httptest.NewRecorder()
	setPlatformRouteCookie(w, r)
	assert.Contains(t, w.Header().Get("Set-Cookie"), PlatformRouteCookie+"=local")

	r.AddCookie(&http.Cookie{Name: PlatformRouteCookie, Value: "local"})
	w = httptest.NewRecorder()
	setPlatformRouteCookie(w, r)
	assert.Empty(t, w.Header().Get("Set-Cookie"), "already set")

	cp := &controlPlane{next: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})}
	w = httptest.NewRecorder()
	cp.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/oauth/proj_x/jwks", nil))
	assert.Empty(t, w.Header().Get("Set-Cookie"), "nobody signed in")
	r = httptest.NewRequest(http.MethodGet, "/api/v1/platform/me", nil)
	r.AddCookie(&http.Cookie{Name: "zitadel_session", Value: "s"})
	w = httptest.NewRecorder()
	cp.ServeHTTP(w, r)
	assert.Contains(t, w.Header().Get("Set-Cookie"), PlatformRouteCookie+"=local")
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
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), drop) })

	cp := Config{Cells: []string{"eu1", "us1"}, Directory: dsn}
	require.NoError(t, migrate(ctx, cp))
	require.NoError(t, migrate(ctx, cp), "migrate runs again on every deploy")
	var views int
	require.NoError(t, admin.QueryRow(ctx, `SELECT count(*) FROM pg_views WHERE schemaname = 'cp_read_v1' AND viewname = 'cell_directory'`).Scan(&views))
	assert.Equal(t, 1, views, "the read contract covers the directory")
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

	require.NoError(t, dir.Put(ctx, "proj_new", "us1"))
	// A project no cell held is remembered briefly; a fresh reader finds it.
	p.plMu.Lock()
	delete(p.pl, "proj_new")
	p.plMu.Unlock()
	pl, found, err := p.Placement(ctx, "proj_new")
	require.NoError(t, err)
	require.True(t, found)
	assert.Equal(t, "us1", pl.Cell)
	assert.Equal(t, "US", pl.Jurisdiction)

	// Without pg_cron the control plane beats; a row the database beats is
	// left to it, and the copy's age of that row is the lag.
	var source string
	require.NoError(t, admin.QueryRow(ctx, `SELECT source FROM zitadel_nextgen.cell_platform_heartbeat`).Scan(&source))
	assert.Equal(t, "app", source)
	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_heartbeat SET source = 'db', at = clock_timestamp() - interval '3 seconds'`)
	require.NoError(t, err)
	require.NoError(t, dir.beat(ctx))
	st = p.probeReplica(ctx)
	assert.True(t, st.dbBeat)
	assert.InDelta(t, 3000, st.staleMs, 1500, "the app writer leaves a running database beat alone")
	// A database beat that stopped is kept fresh by the control plane.
	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_heartbeat SET at = clock_timestamp() - interval '8 seconds'`)
	require.NoError(t, err)
	require.NoError(t, dir.beat(ctx))
	st = p.probeReplica(ctx)
	assert.True(t, st.dbBeat)
	assert.Less(t, st.staleMs, int64(1500), "the app writer takes over a stopped database beat")
	require.NoError(t, migrate(ctx, cp))
	require.NoError(t, admin.QueryRow(ctx, `SELECT source FROM zitadel_nextgen.cell_platform_heartbeat`).Scan(&source))
	assert.Equal(t, "app", source, "migrate without pg_cron hands the beat back to the app")

	_, err = admin.Exec(ctx, `UPDATE zitadel_nextgen.cell_platform_epoch SET epoch = epoch + 1, at = now() WHERE id`)
	require.NoError(t, err)
	st = p.probe(ctx)
	assert.WithinDuration(t, time.Now(), st.epochAt, time.Minute, "a raised epoch reaches the cell")
}

// The start log names the platform databases by host, never with their
// credentials.
func TestDSNHostKeepsCredentialsOut(t *testing.T) {
	assert.Equal(t, "db.example:5432", dsnHost("postgres://cell_reader:s3cret@db.example:5432/postgres?sslmode=require"))
	assert.Equal(t, "", dsnHost(""))
	assert.NotContains(t, dsnHost("host=db.example user=u password=s3cret"), "s3cret")
}
