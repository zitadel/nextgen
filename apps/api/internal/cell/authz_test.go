package cell

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// checkRig is a control plane answering Checks from a fixed answer, and the
// eu1 cell's Remote pointed at it.
type checkRig struct {
	calls   atomic.Int32
	allowed atomic.Bool
	asked   atomic.Value // last CheckQuestion
	remote  *Remote
}

func newCheckRig(t *testing.T) *checkRig {
	t.Helper()
	rig := &checkRig{}
	dir := &Directory{}
	far := time.Now().Add(time.Hour)
	dir.cache.Store("proj_eu", dirEntry{cell: "eu1", until: far})
	dir.cache.Store("proj_us", dirEntry{cell: "us1", until: far})
	cp := &controlPlane{cfg: Config{Secret: []byte("hop-secret"), Cells: []string{"eu1", "us1"}}, dir: dir}
	SetAnswerer(func(_ context.Context, q CheckQuestion) (CheckAnswer, error) {
		rig.calls.Add(1)
		rig.asked.Store(q)
		a := CheckAnswer{Revision: time.Now().UnixMilli(), Allowed: rig.allowed.Load()}
		for range q.ProjectIDs {
			a.Results = append(a.Results, domain.AuthzCheckResult{Allowed: rig.allowed.Load()})
		}
		return a, nil
	})
	t.Cleanup(func() { SetAnswerer(nil) })
	srv := httptest.NewServer(cp)
	t.Cleanup(srv.Close)
	rig.remote = &Remote{
		cfg:   Config{Self: "eu1", Secret: []byte("hop-secret"), Base: srv.URL},
		http:  srv.Client(),
		cache: map[string]cachedCheck{},
	}
	return rig
}

func personCheck(project string) domain.AuthzCheckParams {
	return domain.AuthzCheckParams{
		ProjectID: project, PrincipalHomeProjectID: "proj_platform",
		PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "usr_1",
		ObjectType: "project", Relation: domain.ProjectRoleAdmin,
	}
}

func TestRemoteKeepsAnswersUntilANewerRevision(t *testing.T) {
	rig := newCheckRig(t)
	ctx := context.Background()

	// A denial is kept (briefly): asked once.
	for range 2 {
		allowed, _, err := rig.remote.CheckAuthz(ctx, personCheck("proj_eu"))
		if err != nil || allowed {
			t.Fatalf("denied check = %v %v", allowed, err)
		}
	}
	if n := rig.calls.Load(); n != 1 {
		t.Fatalf("a denial was not kept: %d calls", n)
	}
	// A grant the request carries the revision of is seen at once.
	rig.allowed.Store(true)
	time.Sleep(2 * time.Millisecond) // the grant commits after the denial was answered
	granted := WithMinRevision(ctx, time.Now().UnixMilli())
	if allowed, _, err := rig.remote.CheckAuthz(granted, personCheck("proj_eu")); err != nil || !allowed {
		t.Fatalf("the grant's revision got the kept denial: %v %v", allowed, err)
	}
	// The allow is kept.
	for range 3 {
		allowed, _, err := rig.remote.CheckAuthz(ctx, personCheck("proj_eu"))
		if err != nil || !allowed {
			t.Fatalf("allowed check = %v %v", allowed, err)
		}
	}
	if n := rig.calls.Load(); n != 2 {
		t.Fatalf("an allow was not cached: %d calls", n)
	}
	// A revision newer than the cached answer asks again (the zookie).
	rig.allowed.Store(false)
	newer := WithMinRevision(ctx, time.Now().Add(time.Second).UnixMilli())
	if allowed, _, err := rig.remote.CheckAuthz(newer, personCheck("proj_eu")); err != nil || allowed {
		t.Fatalf("a newer revision got the cached allow: %v %v", allowed, err)
	}
	// And the revoked answer is what the cache now has nothing of.
	if allowed, _, _ := rig.remote.CheckAuthz(ctx, personCheck("proj_eu")); allowed {
		t.Fatal("the stale allow survived a newer revision's miss")
	}
}

func TestRemoteAsksTheTupleOfTheCheck(t *testing.T) {
	rig := newCheckRig(t)
	p := personCheck("proj_eu")
	p.ObjectType, p.Relation, p.ResourceID, p.ResourceTeamID = "user", "viewer", "usr_9", "team_2"
	if _, _, err := rig.remote.CheckAuthz(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	q := rig.asked.Load().(CheckQuestion)
	if q.TupleKey != (CheckTupleKey{User: "user:usr_1", Relation: "viewer", Object: "user:usr_9"}) {
		t.Fatalf("tuple = %+v", q.TupleKey)
	}
	back, err := q.Params()
	if err != nil {
		t.Fatal(err)
	}
	if back != p {
		t.Fatalf("params round trip:\n got %+v\nwant %+v", back, p)
	}
	// A project-wide check names the project and no resource.
	wide := personCheck("proj_eu")
	if _, _, err := rig.remote.CheckAuthz(context.Background(), wide); err != nil {
		t.Fatal(err)
	}
	q = rig.asked.Load().(CheckQuestion)
	if back, _ := q.Params(); back != wide || q.TupleKey.Object != "project:proj_eu" {
		t.Fatalf("project-wide: %+v -> %+v", q, back)
	}
}

func TestControlPlaneAnswersACellOnlyAboutItsProjects(t *testing.T) {
	rig := newCheckRig(t)
	ctx := context.Background()
	if _, _, err := rig.remote.CheckAuthz(ctx, personCheck("proj_us")); err == nil {
		t.Fatal("eu1 was answered about a us1 project")
	}
	if _, err := rig.remote.CheckAuthzProjects(ctx, personCheck(""), []string{"proj_eu", "proj_us"}); err == nil {
		t.Fatal("eu1 was answered about a batch with a us1 project")
	}
	if n := rig.calls.Load(); n != 0 {
		t.Fatalf("the answerer ran %d times", n)
	}
	// Not a cell: no answer at all.
	req := httptest.NewRequest(http.MethodPost, AuthzCheckPath, nil)
	req.Header.Set("Authorization", "Bearer cellfeed.eu1.1.x")
	rec := httptest.NewRecorder()
	(&controlPlane{cfg: Config{Secret: []byte("hop-secret"), Cells: []string{"eu1"}}, dir: &Directory{}}).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("a feed bearer on the check = %d", rec.Code)
	}
}

func TestCheckBearerIsTheCellsOwnForOneQuestion(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	q := []byte(`{"kind":"check"}`)
	eu := Config{Self: "eu1", Secret: []byte("hop-secret")}
	bearer, err := eu.SignCheck(now, q)
	if err != nil {
		t.Fatal(err)
	}
	cp := Config{Secret: []byte("hop-secret"), Cells: []string{"eu1", "us1"}}
	if got, err := cp.VerifyCheck(bearer, now, q); err != nil || got != "eu1" {
		t.Fatalf("verify = %q %v", got, err)
	}
	if _, err := cp.VerifyCheck(bearer, now, []byte(`{"kind":"platform_operator"}`)); err == nil {
		t.Fatal("a check bearer verified for another question")
	}
	if _, err := cp.VerifyCheck(bearer, now.Add(checkBearerTTL+time.Second), q); err == nil {
		t.Fatal("an old check bearer verified")
	}
	feed, _ := eu.SignFeed(now)
	if _, err := cp.VerifyCheck(CheckPrefix+feed[len(FeedPrefix):], now, q); err == nil {
		t.Fatal("a feed signature verified as a check")
	}
}

func TestControlPlaneWritesCarryTheRevision(t *testing.T) {
	cp := &controlPlane{cfg: Config{Cells: []string{"eu1"}}, next: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})}
	before := time.Now().UnixMilli()
	rec := httptest.NewRecorder()
	cp.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/grants", nil))
	rev, err := strconv.ParseInt(rec.Header().Get(AuthzRevisionHeader), 10, 64)
	if err != nil || rev < before {
		t.Fatalf("write revision = %q", rec.Header().Get(AuthzRevisionHeader))
	}
	for _, c := range []struct{ method, path string }{{http.MethodGet, "/api/v1/grants"}, {http.MethodPost, "/fail"}} {
		rec := httptest.NewRecorder()
		cp.ServeHTTP(rec, httptest.NewRequest(c.method, c.path, nil))
		if v := rec.Header().Get(AuthzRevisionHeader); v != "" {
			t.Fatalf("%s %s carried revision %q", c.method, c.path, v)
		}
	}
}

func TestRequestRevisionIsHeldToTheClock(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set(AuthzRevisionHeader, "99999999999999")
	if got, want := requestRevision(r, now), now.Add(revisionSlack).UnixMilli(); got != want {
		t.Fatalf("far-future revision = %d, want %d", got, want)
	}
	r.Header.Set(AuthzRevisionHeader, "nope")
	if got := requestRevision(r, now); got != 0 {
		t.Fatalf("junk revision = %d", got)
	}
}
