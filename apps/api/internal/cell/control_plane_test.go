package cell

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/openapi/bundled"
)

// TestControlPlaneOperationsMatchTheSpec: the router's list is the spec's
// x-zitadel-control-plane operations, no more and no fewer (run
// `go generate ./api` after changing the marker).
func TestControlPlaneOperationsMatchTheSpec(t *testing.T) {
	src, err := io.ReadAll(bundled.Reader())
	require.NoError(t, err)
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.Unmarshal(src, &doc))
	var want []string
	for path, item := range doc.Paths {
		for method, raw := range item {
			var op struct {
				OperationID  string `json:"operationId"`
				ControlPlane bool   `json:"x-zitadel-control-plane"`
			}
			if json.Unmarshal(raw, &op) != nil || !op.ControlPlane {
				continue
			}
			want = append(want, strings.ToUpper(method)+" "+path+" "+op.OperationID)
			assert.True(t, strings.HasPrefix(path, "/projects"), "%s: the control plane's project operations live under /projects", op.OperationID)
		}
	}
	got := make([]string, 0, len(controlPlaneOperations))
	for _, op := range controlPlaneOperations {
		got = append(got, op.Method+" "+op.Path+" "+op.Operation)
	}
	sort.Strings(want)
	sort.Strings(got)
	require.NotEmpty(t, want)
	assert.Equal(t, want, got, "control_plane_gen.go is stale: run go generate ./api")
}

// TestControlPlaneServesAProjectsLifecycle: a project's lifecycle and access
// are the control plane's; what the project holds is its cell's.
func TestControlPlaneServesAProjectsLifecycle(t *testing.T) {
	for _, tc := range []struct {
		method, rest string
		want         bool
	}{
		{http.MethodPost, "/projects", true},
		{http.MethodGet, "/projects/proj_1", true},
		{http.MethodPatch, "/projects/proj_1", true},
		{http.MethodGet, "/projects/proj_1/members", true},
		{http.MethodPost, "/projects/proj_1/claim/init", true},
		{http.MethodPost, "/projects/proj_1/role_assignments/query", true},
		{http.MethodDelete, "/projects/proj_1/invitations/inv_1", true},
		{http.MethodGet, "/projects/proj_1/users/usr_1", false},
		{http.MethodPost, "/projects/proj_1/teams/query", false},
		{http.MethodDelete, "/projects/proj_1", false},
		{http.MethodGet, "/projects//members", false},
	} {
		assert.Equal(t, tc.want, controlPlaneServes(tc.method, tc.rest), "%s %s", tc.method, tc.rest)
	}
}

// TestReadOnlyWritesMatchTheSpec: the router's list of queries that take a
// POST body is the spec's x-zitadel-read-only operations whose method is not
// GET or HEAD (run `go generate ./api` after changing the marker).
func TestReadOnlyWritesMatchTheSpec(t *testing.T) {
	src, err := io.ReadAll(bundled.Reader())
	require.NoError(t, err)
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.Unmarshal(src, &doc))
	var want []string
	for path, item := range doc.Paths {
		for method, raw := range item {
			var op struct {
				OperationID string `json:"operationId"`
				ReadOnly    bool   `json:"x-zitadel-read-only"`
			}
			m := strings.ToUpper(method)
			if json.Unmarshal(raw, &op) != nil || !op.ReadOnly || m == http.MethodGet || m == http.MethodHead {
				continue
			}
			want = append(want, m+" "+path+" "+op.OperationID)
		}
	}
	got := make([]string, 0, len(readOnlyWrites))
	for _, op := range readOnlyWrites {
		got = append(got, op.Method+" "+op.Path+" "+op.Operation)
	}
	sort.Strings(want)
	sort.Strings(got)
	require.NotEmpty(t, want)
	assert.Equal(t, want, got, "control_plane_gen.go is stale: run go generate ./api")

	assert.True(t, readOnlyWrite(http.MethodPost, "/projects/proj_1/users/query"))
	assert.False(t, readOnlyWrite(http.MethodPost, "/projects/proj_1/users"), "a create")
	assert.False(t, readOnlyWrite(http.MethodDelete, "/projects/proj_1/users/query"), "another method")
}
