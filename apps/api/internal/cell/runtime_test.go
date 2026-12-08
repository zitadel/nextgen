package cell

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestTwoRuntimesInOneProcessKeepTheirOwnState: the lead's process holds a
// cell's runtime and the control plane's; neither sees the other's
// identity, claim service or control plane beside it.
func TestTwoRuntimesInOneProcessKeepTheirOwnState(t *testing.T) {
	cellRT := New(Config{Self: "eu1", Lead: "eu1", Secret: []byte("s"), Base: "https://edge.example"})
	cpRT := New(Config{Cells: []string{"eu1", "us1"}, Secret: []byte("s"), Base: "https://edge.example"})

	assert.True(t, cellRT.Config().IsCell())
	assert.False(t, cellRT.Config().IsControlPlane())
	assert.True(t, cpRT.Config().IsControlPlane())
	assert.False(t, cpRT.Config().IsCell())
	assert.True(t, strings.Contains(cellRT.Config().MintSecret("proj_1", "a.b.c.d.e"), "proj_1"))

	cpRT.SetClaimAnswerer(func(context.Context, ClaimQuestion) (int, []byte) { return http.StatusOK, nil })
	cellRT.SetLocalPlatform(http.NotFoundHandler())
	assert.NotNil(t, cpRT.Config().claimAnswerer())
	assert.Nil(t, cellRT.Config().claimAnswerer())
	assert.NotNil(t, cellRT.Config().localPlatform())
	assert.Nil(t, cpRT.Config().localPlatform())

	var none *Runtime
	assert.False(t, none.Config().IsCell(), "no runtime is a server without cells")
	assert.Nil(t, none.PlatformRemote())
}
