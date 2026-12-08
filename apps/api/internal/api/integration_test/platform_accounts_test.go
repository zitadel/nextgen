//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestThePlatformsAccountsAreOnlyAtPlatformPaths: a person signed in to the
// platform reads their own account and session at /platform/me and
// /platform/sessions/me. The platform project's paths for its users, teams
// and sessions are refused with req.not_found naming the /platform path; its
// other paths (flows, flow definitions) stay project paths.
func TestThePlatformsAccountsAreOnlyAtPlatformPaths(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	userID, _ := harness.CreateUserOwnedByTeam(t, platform.ID)
	cookie := sessionCookieIn(t, platform, userID)

	status, body := consoleCall(t, cookie, http.MethodGet, "/platform/me", "")
	require.Equal(t, http.StatusOK, status, body)
	var me struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &me))
	assert.Equal(t, userID, me.ID)

	status, body = consoleCall(t, cookie, http.MethodGet, "/platform/sessions/me", "")
	require.Equal(t, http.StatusOK, status, body)
	assert.Contains(t, body, platform.ID)

	for path, use := range map[string]string{
		"/projects/" + platform.ID + "/users/me":         "/api/v1/platform/me",
		"/projects/" + platform.ID + "/sessions/me":      "/api/v1/platform/sessions/me",
		"/projects/" + platform.ID + "/users/" + userID:  "/api/v1/platform/users/" + userID,
		"/projects/" + platform.ID + "/sessions/me/csrf": "/api/v1/platform/sessions/me/csrf",
	} {
		status, body := consoleCall(t, cookie, http.MethodGet, path, "")
		require.Equal(t, http.StatusNotFound, status, path+": "+body)
		assert.Equal(t, "req.not_found", errorCode([]byte(body)), path)
		assert.Contains(t, body, use, path)
	}
	status, body = consoleCall(t, cookie, http.MethodPost, "/projects/"+platform.ID+"/teams/query", `{}`)
	require.Equal(t, http.StatusNotFound, status, body)
	assert.Contains(t, body, "/api/v1/platform/teams/query")

	status, body = consoleCall(t, cookie, http.MethodGet, "/projects/"+platform.ID+"/flow_definitions", "")
	assert.NotEqual(t, http.StatusNotFound, status, "the platform's sign-in setup stays a project path: "+body)
}
