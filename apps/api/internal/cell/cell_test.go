package cell

import (
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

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
	_, _, ok := secretOf(r)
	assert.False(t, ok)
	// A secret names its project; its cell is the placements'.
	r.Header.Set("Authorization", "Bearer zsk_proj_1.a.b.c.d.e")
	cell, project, ok := secretOf(r)
	assert.True(t, ok)
	assert.Equal(t, "", cell)
	assert.Equal(t, "proj_1", project)
	// Older secrets named their cell.
	r.Header.Set("Authorization", "Bearer zsk_us1_a.b.c.d.e")
	cell, _, ok = secretOf(r)
	assert.True(t, ok)
	assert.Equal(t, "us1", cell)
	r.Header.Set("Authorization", "Bearer zsk_eu1_proj_1.a.b.c.d.e")
	cell, project, ok = secretOf(r)
	assert.True(t, ok)
	assert.Equal(t, "eu1", cell)
	assert.Equal(t, "proj_1", project)
	r.Header.Set("Authorization", "Bearer a.b.c.d.e")
	_, _, ok = secretOf(r)
	assert.False(t, ok)
}

func TestFeedBearerNamesItsCell(t *testing.T) {
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: []byte("control-plane-secret")}
	now := time.Now()
	eu1 := Config{Self: "eu1", HopKey: cp.hopKey("eu1")}
	bearer, err := eu1.SignFeed(now)
	require.NoError(t, err)
	cellID, err := cp.VerifyFeed(bearer, now)
	require.NoError(t, err)
	assert.Equal(t, "eu1", cellID)

	_, err = cp.VerifyFeed(bearer, now.Add(10*time.Minute))
	assert.Error(t, err, "an old feed bearer is refused")
	forged := FeedPrefix + "us1" + bearer[len(FeedPrefix+"eu1"):]
	_, err = cp.VerifyFeed(forged, now)
	assert.Error(t, err, "eu1's key signs nothing for us1")
	_, err = Config{Cells: []string{"us1"}, Secret: cp.Secret}.VerifyFeed(bearer, now)
	assert.Error(t, err, "a cell the control plane does not know is refused")
}

func TestRequestProject(t *testing.T) {
	q := url.Values{}
	for path, want := range map[string]string{
		"/oauth/proj_01ABC/.well-known/openid-configuration": "proj_01ABC",
		"/api/v1/projects/proj_01ABC/origins":                "proj_01ABC",
		"/api/v1/projects/proj_01ABC":                        "proj_01ABC",
		"/api/v1/users/user_1":                               "",
		"/oauth/not-a-project/x":                             "",
		"/livez":                                             "",
	} {
		got, ok := requestProject(path, q)
		assert.Equal(t, want != "", ok, path)
		assert.Equal(t, want, got, path)
	}
	got, ok := requestProject("/api/v1/schemas", url.Values{"project_id": {"proj_01XYZ"}})
	assert.True(t, ok)
	assert.Equal(t, "proj_01XYZ", got)
}

func TestBasesAddressServersDirectly(t *testing.T) {
	edge := Config{Base: "https://edge.example"}
	if got := edge.CellBase("us1"); got != "https://edge.example/us1" {
		t.Fatalf("edge cell base = %q", got)
	}
	if got := edge.ControlPlaneBase(); got != "https://edge.example" {
		t.Fatalf("edge control plane base = %q", got)
	}
	direct := Config{Base: "https://edge.example", Bases: map[string]string{"us1": "https://us1.run.app", ControlPlanePath: "https://cp.run.app"}}
	if got := direct.CellBase("us1"); got != "https://us1.run.app" {
		t.Fatalf("direct cell base = %q", got)
	}
	if got := direct.CellBase("eu1"); got != "https://edge.example/eu1" {
		t.Fatalf("a cell without a direct base = %q", got)
	}
	if got := direct.CellBase(ControlPlanePath); got != "https://cp.run.app" {
		t.Fatalf("control plane relay base = %q", got)
	}
	if got := direct.ControlPlaneBase(); got != "https://cp.run.app" {
		t.Fatalf("direct control plane base = %q", got)
	}
}
