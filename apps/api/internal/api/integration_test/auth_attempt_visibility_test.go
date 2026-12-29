//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/service"
)

// The attempt operations take the project secret, and know no attempt that a
// login flow opened: the flow completes that one itself.
func TestAuthAttemptOperations(t *testing.T) {
	t.Parallel()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	attempt, err := harness.EnsureAuthAttemptService(t).Create(t.Context(), service.CreateAuthAttemptInput{
		ProjectID: project.ID,
		FlowID:    "flow_" + helpers.RandString(8),
	})
	require.NoError(t, err)
	publishable, err := harness.EnsureTokenService(t).GenerateJWE(t.Context(), project.PreviewToken())
	require.NoError(t, err)

	base := "/projects/" + project.ID + "/auth_attempts/" + attempt.ID
	for name, call := range map[string]struct{ method, path, body string }{
		"read":      {http.MethodGet, "", ""},
		"challenge": {http.MethodPost, "/challenges", `{"method":"password"}`},
		"verify":    {http.MethodPost, "/challenges/ch_01J0Z9KX7Y0Q2Y7JX5M9K2YF3C/verify", `{"password":"a password"}`},
		"handoff":   {http.MethodPost, "/handoff", ""},
	} {
		status, body := bearerCall(t, harness.ProjectSecret(t, project), call.method, base+call.path, call.body)
		assert.Equal(t, http.StatusNotFound, status, "%s with the project secret: %s", name, body)
		status, body = bearerCall(t, publishable, call.method, base+call.path, call.body)
		assert.Equal(t, http.StatusUnauthorized, status, "%s with the publishable key: %s", name, body)
		assert.Contains(t, body, "Send the project secret", name)
	}
}
