package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.zitadel.com/zitadel/v5/api"
)

// A project operation called with PlatformProjectID goes to the platform's
// own path, the one the API serves it at; another project's stays on its
// project path.
func TestPlatformProjectOperationsGoToThePlatformsPath(t *testing.T) {
	t.Parallel()
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"req.not_found","message":"not found"}`))
	}))
	t.Cleanup(srv.Close)

	c, err := api.New(srv.URL+"/zitadel", bearer("token"), api.WithClient(api.PlatformClient(srv.Client())))
	require.NoError(t, err)
	_, _ = c.GetProject(t.Context(), api.GetProjectParams{ProjectID: api.PlatformProjectID})
	_, _ = c.QueryUsers(t.Context(), &api.QueryUsersRequest{}, api.QueryUsersParams{ProjectID: api.PlatformProjectID})
	_, _ = c.QueryUsers(t.Context(), &api.QueryUsersRequest{}, api.QueryUsersParams{ProjectID: "proj_platformx"})
	_, _ = c.QueryUsers(t.Context(), &api.QueryUsersRequest{}, api.QueryUsersParams{ProjectID: "proj_acme"})
	// A parameter keeps its escaping, and one that spells the platform
	// project's path is no path of its own.
	_, _ = c.GetVariable(t.Context(), api.GetVariableParams{ProjectID: api.PlatformProjectID, VariableName: "a/b"})
	_, _ = c.GetVariable(t.Context(), api.GetVariableParams{ProjectID: "proj_acme", VariableName: "x/api/v1/projects/proj_platform"})

	assert.Equal(t, []string{
		"/zitadel/api/v1/platform",
		"/zitadel/api/v1/platform/users/query",
		"/zitadel/api/v1/projects/proj_platformx/users/query",
		"/zitadel/api/v1/projects/proj_acme/users/query",
		"/zitadel/api/v1/platform/variables/a%2Fb",
		"/zitadel/api/v1/projects/proj_acme/variables/x%2Fapi%2Fv1%2Fprojects%2Fproj_platform",
	}, paths)
}
