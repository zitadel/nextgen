package cell

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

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

// TestPlatformKeepsTheHighestEpochItRead: an epoch is only raised, so a
// lower one read later (a copy behind) or none (both databases unreachable)
// does not lower it; with none read at all there is no epoch, and the
// credential is answered 503.
func TestPlatformKeepsTheHighestEpochItRead(t *testing.T) {
	p := platformAt(platformState{})
	_, err := p.EpochAt(t.Context())
	assert.ErrorIs(t, err, ErrPlatformUnavailable(), "no epoch read yet, and the primary cannot be read")

	raised := time.Now().Add(-time.Minute)
	p.seeEpoch(raised)
	p.seeEpoch(time.Unix(0, 0))
	got, err := p.EpochAt(t.Context())
	require.NoError(t, err)
	assert.Equal(t, raised, got)
}

// TestOneClientCannotSpendTheOthersConfirmations: a client that sends many
// made-up credentials, each refused by the copy, spends its own looks at the
// primary and then gets 503, while a credential another client was given a
// moment ago, which the copy does not have yet, is still confirmed.
func TestOneClientCannotSpendTheOthersConfirmations(t *testing.T) {
	ctx := t.Context()
	p := platformAt(platformState{replicaOK: true, primaryOK: true, primaryKnown: true})
	check := func(client, credential string, primaryHasIt bool) error {
		_, err := ReadConfirmed(ctx, p, ConfirmCredential, client, credential,
			func(_ context.Context, primary bool) (bool, error) { return primary && primaryHasIt, nil },
			func(found bool, err error) bool { return err == nil && !found })
		return err
	}
	unavailable := 0
	for i := range 200 {
		if errors.Is(check("203.0.113.7", fmt.Sprintf("made-up-%d", i), false), domain.ErrUnavailable()) {
			unavailable++
		}
	}
	assert.Equal(t, 200-int(confirmClientBurst), unavailable, "past its own budget the flooding client gets 503")
	assert.NoError(t, check("198.51.100.4", "fresh", true), "another client's fresh credential is confirmed")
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

// TestAReadOnTheWriterHasTheConfirmationsDeadline: with the copy behind or
// unreachable, a read on a writer that hangs waits PlatformReadTimeout, as a
// confirmation does, not until the probe marks the writer down.
func TestAReadOnTheWriterHasTheConfirmationsDeadline(t *testing.T) {
	p := platformAt(platformState{primaryOK: true, primaryKnown: true})
	require.True(t, p.Source(t.Context()).Primary)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	start := time.Now()
	_, err := ReadConfirmed(ctx, p, ConfirmCheck, "", "k",
		func(ctx context.Context, _ bool) (bool, error) { <-ctx.Done(); return false, ctx.Err() },
		func(found bool, err error) bool { return err == nil && !found })
	assert.Error(t, err)
	assert.Less(t, time.Since(start), PlatformReadTimeout+500*time.Millisecond)
}
