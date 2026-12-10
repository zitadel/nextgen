package cell

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestHopIsBoundToItsCell(t *testing.T) {
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: []byte("control-plane-secret")}
	person := Person{User: "usr_1", Home: "proj_platform", Ceiling: []string{"project.read"}, Limited: true}
	binding := RequestBinding("GET", "/api/v1/projects/proj_1/teams", "", nil)
	hop, err := cp.SignHop("proj_1", "eu1", person, binding)
	require.NoError(t, err)

	eu1 := Config{Self: "eu1", Secret: cp.Secret}
	got, err := eu1.VerifyHop(hop)
	require.NoError(t, err)
	assert.Equal(t, Hop{Project: "proj_1", Person: person, Request: binding}, got)

	// A hop always names the person it acts for and the request it is for:
	// it grants nothing itself.
	_, err = cp.SignHop("proj_1", "eu1", Person{}, binding)
	assert.Error(t, err)
	_, err = cp.SignHop("proj_1", "eu1", person, "")
	assert.Error(t, err)

	us1 := Config{Self: "us1", Secret: cp.Secret}
	_, err = us1.VerifyHop(hop)
	assert.Error(t, err, "a hop for eu1 is worthless in us1")

	// A cell given only its own derived key verifies its hops, and its key
	// signs nothing another cell accepts.
	eu1Only := Config{Self: "eu1", HopKey: cp.hopKey("eu1")}
	got, err = eu1Only.VerifyHop(hop)
	require.NoError(t, err)
	assert.Equal(t, "proj_1", got.Project)
	_, err = eu1Only.VerifyHop(HopPrefix + "x.y")
	assert.Error(t, err)
}

func TestMintSecretPrefixesOnlyOnACell(t *testing.T) {
	assert.Equal(t, "zsk_proj_1.a.b.c.d.e", Config{Self: "eu1"}.MintSecret("proj_1", "a.b.c.d.e"))
	assert.Equal(t, "a.b.c.d.e", Config{Cells: []string{"eu1"}}.MintSecret("proj_1", "a.b.c.d.e"))
	assert.Equal(t, "a.b.c.d.e", Config{Self: "eu1"}.MintSecret("not a project", "a.b.c.d.e"))
	s, ok := domain.SplitCellSecret(Config{Self: "us1"}.MintSecret("proj_1", "a.b.c.d.e"))
	assert.True(t, ok)
	assert.Equal(t, domain.CellSecret{Project: "proj_1", JWE: "a.b.c.d.e"}, s)
}

func TestSecretOf(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/users", nil)
	_, ok := secretOf(r)
	assert.False(t, ok)
	// A secret names its project; its cell is the placements'.
	r.Header.Set("Authorization", "Bearer zsk_proj_1.a.b.c.d.e")
	project, ok := secretOf(r)
	assert.True(t, ok)
	assert.Equal(t, "proj_1", project)
	for _, bearer := range []string{"zsk_us1_a.b.c.d.e", "zsk_eu1_proj_1.a.b.c.d.e", "a.b.c.d.e"} {
		r.Header.Set("Authorization", "Bearer "+bearer)
		_, ok = secretOf(r)
		assert.False(t, ok, bearer)
	}
}

func TestCellProject(t *testing.T) {
	for path, want := range map[string]string{
		"/api/v1/projects/proj_01ABC/origins":  "proj_01ABC",
		"/api/v1/projects/proj_01ABC/users/me": "proj_01ABC",
		"/api/v1/projects/proj_01ABC":          "",
		"/api/v1/projects/proj_01ABC/members":  "proj_01ABC",
		"/api/v1/projects/proj_01ABC//":        "",
		"/api/v1/projects/not-a-project/users": "",
		"/api/v1/platform/me/projects":         "",
		"/oauth/proj_01ABC/x":                  "",
		"/livez":                               "",
	} {
		got, ok := cellProject(path)
		assert.Equal(t, want != "", ok, path)
		assert.Equal(t, want, got, path)
	}
}

func TestBasesAddressServersDirectly(t *testing.T) {
	edge := Config{Base: "https://edge.example"}
	if got := edge.cellBase("us1"); got != "https://edge.example/us1" {
		t.Fatalf("edge cell base = %q", got)
	}
	if got := edge.controlPlaneBase(); got != "https://edge.example" {
		t.Fatalf("edge control plane base = %q", got)
	}
	direct := Config{Base: "https://edge.example", Bases: map[string]string{"us1": "https://us1.run.app", controlPlanePath: "https://cp.run.app"}}
	if got := direct.cellBase("us1"); got != "https://us1.run.app" {
		t.Fatalf("direct cell base = %q", got)
	}
	if got := direct.cellBase("eu1"); got != "https://edge.example/eu1" {
		t.Fatalf("a cell without a direct base = %q", got)
	}
	if got := direct.cellBase(controlPlanePath); got != "https://cp.run.app" {
		t.Fatalf("control plane relay base = %q", got)
	}
	if got := direct.controlPlaneBase(); got != "https://cp.run.app" {
		t.Fatalf("direct control plane base = %q", got)
	}
}

// TestACellAnswersItsHealthChecksItself: a load balancer that checks a cell
// keeps it while the control plane is down.
func TestACellAnswersItsHealthChecksItself(t *testing.T) {
	h := wrap(Config{Self: "eu1", Secret: []byte("hop-secret"), Base: "http://127.0.0.1:1"},
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, path := range []string{"/livez", "/readyz", "/api/v1/livez"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		assert.Equal(t, http.StatusOK, w.Code, path)
	}
}

// TestAServerWithNowhereToRelayToSaysSo: a cell or control plane with no
// base fails every relay, so it logs an error at start.
func TestAServerWithNowhereToRelayToSaysSo(t *testing.T) {
	var logged atomic.Int32
	previous := slog.Default()
	slog.SetDefault(slog.New(countingHandler{msg: "cell: no NEXTGEN_CELL_BASE or NEXTGEN_CELL_BASES: every relay to another server fails", n: &logged}))
	t.Cleanup(func() { slog.SetDefault(previous) })
	for _, c := range []struct {
		cfg  Config
		logs int32
	}{
		{Config{Self: "eu1"}, 1},
		{Config{Cells: []string{"eu1"}}, 1},
		{Config{Self: "eu1", Base: "https://auth.example.test"}, 0},
		{Config{Cells: []string{"eu1"}, Bases: map[string]string{"eu1": "http://eu1.internal"}}, 0},
		{Config{}, 0},
	} {
		logged.Store(0)
		wrap(c.cfg, http.NotFoundHandler())
		assert.Equal(t, c.logs, logged.Load(), "%+v", c.cfg)
	}
}

// TestTheRegionFallsBackToAWS: on ECS only AWS_REGION names the region; on
// Vercel, whose functions have it too, VERCEL_REGION wins.
func TestTheRegionFallsBackToAWS(t *testing.T) {
	t.Setenv("NEXTGEN_REGION", "")
	t.Setenv("VERCEL_REGION", "")
	t.Setenv("AWS_REGION", "eu-central-1")
	assert.Equal(t, "eu-central-1", servingRegion())
	t.Setenv("VERCEL_REGION", "fra1")
	assert.Equal(t, "fra1", servingRegion())
	t.Setenv("NEXTGEN_REGION", "eu")
	assert.Equal(t, "eu", servingRegion())
}
