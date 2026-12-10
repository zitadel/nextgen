//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
)

// TestThePlatformIsOnlyAtPlatformPaths: a person signed in to the platform
// reads their own account and session at /platform/me and
// /platform/sessions/me, and the platform's sign-in setup at its /platform
// paths, a schema named by its URL among them. Every path of the platform
// project is refused with req.not_found, naming the /platform path where
// there is one.
func TestThePlatformIsOnlyAtPlatformPaths(t *testing.T) {
	t.Parallel()
	platform := harness.EnsurePlatformProject(t)
	userID, _ := harness.CreateUserOwnedByTeam(t, platform.ID)
	harness.SeedProjectAdmin(t, platform.ID, userID)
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

	status, body = consoleCall(t, cookie, http.MethodGet, "/platform", "")
	require.Equal(t, http.StatusOK, status, body)
	assert.Contains(t, body, platform.ID)

	status, body = consoleCall(t, cookie, http.MethodGet, "/platform/flow_definitions", "")
	require.Equal(t, http.StatusOK, status, body)

	seeded := apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL)
	status, body = consoleCall(t, cookie, http.MethodGet, "/platform/schemas/"+url.PathEscape(seeded), "")
	require.Equal(t, http.StatusOK, status, body)

	for path, use := range map[string]string{
		"/projects/" + platform.ID + "/users/me":         "/api/v1/platform/me",
		"/projects/" + platform.ID + "/sessions/me":      "/api/v1/platform/sessions/me",
		"/projects/" + platform.ID + "/users/" + userID:  "/api/v1/platform/users/" + userID,
		"/projects/" + platform.ID + "/sessions/me/csrf": "/api/v1/platform/sessions/me/csrf",
		"/projects/" + platform.ID + "/flow_definitions": "/api/v1/platform/flow_definitions",
		"/projects/" + platform.ID:                       "/api/v1/platform.",
		"/projects/" + platform.ID + "/claim/status":     "under /api/v1/platform.",
	} {
		status, body := consoleCall(t, cookie, http.MethodGet, path, "")
		require.Equal(t, http.StatusNotFound, status, path+": "+body)
		assert.Equal(t, "req.not_found", errorCode([]byte(body)), path)
		assert.Contains(t, body, use, path)
	}
	status, body = consoleCall(t, cookie, http.MethodPost, "/projects/"+platform.ID+"/teams/query", `{}`)
	require.Equal(t, http.StatusNotFound, status, body)
	assert.Contains(t, body, "/api/v1/platform/teams/query")
}
