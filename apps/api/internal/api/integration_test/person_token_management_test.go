//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestManagementThroughAPersonsToken pins what ADR 094 §5 opens to a
// person's token beyond what a Console session calls: a project's variables,
// sessions and sign-in configuration, each at the role its handler asks. The
// reserved platform project's operator-only rule is in
// TestCoverCheckWithoutAnOperator, which owns that harness.
func TestManagementThroughAPersonsToken(t *testing.T) {
	t.Parallel()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false)
	require.NoError(t, err)

	// member is a platform person holding relation on projectID, with a token
	// for the API carrying scopes.
	member := func(t *testing.T, projectID string, seed func(testing.TB, string, string) *domain.AuthzAssignment, scopes ...string) (userID, token string) {
		t.Helper()
		session, _ := personWithPersonalTeam(t)
		userID = *session.UserID
		seed(t, projectID, userID)
		return userID, harness.AccessToken(t, session, helpers.APIAudience, scopes...)
	}
	variable := func() string { return "AGENT_" + strings.ToUpper(helpers.RandString(8)) }

	t.Run("an editor's token sets and removes a project's variables", func(t *testing.T) {
		t.Parallel()
		_, token := member(t, project.ID, harness.SeedProjectEditor, "variable.write", "variable.read")
		name := variable()

		status, answer := bearerCall(t, token, http.MethodPatch, "/projects/"+project.ID+"/variables", `{"`+name+`":"set by an agent"}`)
		require.Equal(t, http.StatusOK, status, answer)
		status, answer = bearerCall(t, token, http.MethodGet, "/projects/"+project.ID+"/variables", "")
		require.Equal(t, http.StatusOK, status, answer)
		assert.Contains(t, answer, "set by an agent")

		status, answer = bearerCall(t, token, http.MethodDelete, "/projects/"+project.ID+"/variables/"+name, "")
		require.Less(t, status, 300, answer)
	})

	t.Run("a viewer's token is refused a variable write", func(t *testing.T) {
		t.Parallel()
		_, token := member(t, project.ID, harness.SeedProjectViewer, "variable.write")
		status, answer := bearerCall(t, token, http.MethodPatch, "/projects/"+project.ID+"/variables", `{"`+variable()+`":"no"}`)
		require.Equal(t, http.StatusForbidden, status, answer)
		assert.Equal(t, "var.permission_denied", errorCode([]byte(answer)))
	})

	t.Run("an admin's token lists the project's sessions and an editor's does not", func(t *testing.T) {
		t.Parallel()
		_, admin := member(t, project.ID, harness.SeedProjectAdmin, "session.read")
		status, answer := bearerCall(t, admin, http.MethodPost, "/projects/"+project.ID+"/sessions/query", `{}`)
		require.Equal(t, http.StatusOK, status, answer)

		_, editor := member(t, project.ID, harness.SeedProjectEditor, "session.read")
		status, answer = bearerCall(t, editor, http.MethodPost, "/projects/"+project.ID+"/sessions/query", `{}`)
		require.Equal(t, http.StatusForbidden, status, answer)
	})

	t.Run("through the MCP endpoint they are tools for a person's token", func(t *testing.T) {
		t.Parallel()
		session, _ := personWithPersonalTeam(t)
		bearer := harness.AccessToken(t, session, helpers.EndpointAudience,
			"variable.write", "schema.write", "session.read", "session.delete", "connection.write", "application.write", "release.write", "deployment.write", "user.set_password", "team.delete",
			"project.write")
		server := newMCPServer(t)
		tools := func(below string) map[string]bool {
			client, err := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil).Connect(t.Context(),
				&sdk.StreamableClientTransport{
					Endpoint:   server.URL + below,
					HTTPClient: &http.Client{Transport: projectSecret{secret: bearer}},
				}, nil)
			require.NoError(t, err)
			t.Cleanup(func() { _ = client.Close() })
			listed, err := client.ListTools(t.Context(), nil)
			require.NoError(t, err)
			names := map[string]bool{}
			for _, tool := range listed.Tools {
				names[tool.Name] = true
			}
			return names
		}
		names := tools("")
		for _, name := range []string{
			"setVariables", "deleteVariable", "publishSchema", "querySessions", "getSession", "revokeSession",
			"publishConnection", "publishApplication", "rotateApplicationClientSecret",
			"setUserPassword", "deactivateTeam",
		} {
			assert.True(t, names[name], name)
		}
		// The apply is too heavy for every list: it is a tool where the URL
		// names its set.
		assert.False(t, names["publishConfiguration"])
		assert.True(t, tools("/x/publish_configuration")["publishConfiguration"])
		for _, name := range []string{"createProjectClaim", "getProjectClaimStatus", "queryProjects"} {
			assert.False(t, names[name], "%s stays with the project secret", name)
		}
	})
}
