package cell

import (
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestHopIsBoundToItsCell(t *testing.T) {
	cp := Config{Cells: []string{"eu1", "us1"}, Secret: []byte("control-plane-secret")}
	hop, err := cp.SignHop("proj_1", "eu1")
	require.NoError(t, err)

	eu1 := Config{Self: "eu1", Secret: cp.Secret}
	project, err := eu1.VerifyHop(hop)
	require.NoError(t, err)
	assert.Equal(t, "proj_1", project)

	us1 := Config{Self: "us1", Secret: cp.Secret}
	_, err = us1.VerifyHop(hop)
	assert.Error(t, err, "a hop for eu1 is worthless in us1")

	// A cell given only its own derived key verifies its hops, and its key
	// signs nothing another cell accepts.
	eu1Only := Config{Self: "eu1", HopKey: cp.hopKey("eu1")}
	project, err = eu1Only.VerifyHop(hop)
	require.NoError(t, err)
	assert.Equal(t, "proj_1", project)
	_, err = eu1Only.VerifyHop(HopPrefix + "x.y")
	assert.Error(t, err)
}

func TestMintSecretPrefixesOnlyOnACell(t *testing.T) {
	assert.Equal(t, "zsk_eu1_proj_1.a.b.c.d.e", Config{Self: "eu1"}.MintSecret("proj_1", "a.b.c.d.e"))
	assert.Equal(t, "a.b.c.d.e", Config{Cells: []string{"eu1"}}.MintSecret("proj_1", "a.b.c.d.e"))
	assert.Equal(t, "zsk_eu1_a.b.c.d.e", Config{Self: "eu1"}.MintSecret("not a project", "a.b.c.d.e"))
	s, ok := domain.SplitCellSecret(Config{Self: "us1"}.MintSecret("proj_1", "a.b.c.d.e"))
	assert.True(t, ok)
	assert.Equal(t, domain.CellSecret{Cell: "us1", Project: "proj_1", JWE: "a.b.c.d.e"}, s)
}

func TestSecretCell(t *testing.T) {
	r := httptest.NewRequest("GET", "/api/v1/users", nil)
	_, ok := secretCell(r)
	assert.False(t, ok)
	r.Header.Set("Authorization", "Bearer zsk_us1_a.b.c.d.e")
	cell, ok := secretCell(r)
	assert.True(t, ok)
	assert.Equal(t, "us1", cell)
	r.Header.Set("Authorization", "Bearer zsk_eu1_proj_1.a.b.c.d.e")
	cell, ok = secretCell(r)
	assert.True(t, ok)
	assert.Equal(t, "eu1", cell)
	r.Header.Set("Authorization", "Bearer a.b.c.d.e")
	_, ok = secretCell(r)
	assert.False(t, ok)
}
