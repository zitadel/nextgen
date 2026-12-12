//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
)

// TestPlatformTeamsOfTheirMembers pins ADR 101's decision that a customer may
// create teams in the platform project: a person signed in to the platform
// creates one without a role there and joins it as its first member, and the
// active members of a team of the platform project read, rename and
// deactivate it and change its members. Anyone else is answered as before.
func TestPlatformTeamsOfTheirMembers(t *testing.T) {
	t.Parallel()

	platform := harness.EnsurePlatformProject(t)
	creatorID := platformUser(t)
	creator := platformSessionCookie(t, creatorID)
	colleagueID := platformUser(t)
	colleague := platformSessionCookie(t, colleagueID)
	outsiderID := platformUser(t)
	outsider := platformSessionCookie(t, outsiderID)
	outsiderToken := harness.AccessToken(t, harness.CreateActiveSession(t, platform.ID, outsiderID), helpers.APIAudience, "team.delete")

	status, body := consoleCall(t, creator, http.MethodPost, "/platform/teams", `{"name":"`+helpers.TeamName()+`"}`)
	require.Equal(t, http.StatusCreated, status, body)
	var team struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &team), body)
	cleanupPlatformTeam(t, platform.ID, team.ID)
	teamPath := "/platform/teams/" + team.ID

	t.Run("the creator is its first member", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodGet, "/platform/users/me/teams", "")
		require.Equal(t, http.StatusOK, status, body)
		assert.Contains(t, body, team.ID)
	})

	t.Run("the creator reads and renames it", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodGet, teamPath, "")
		require.Equal(t, http.StatusOK, status, body)
		status, body = consoleCall(t, creator, http.MethodPatch, teamPath, `{"name":"`+helpers.TeamName()+`"}`)
		require.Equal(t, http.StatusOK, status, body)
	})

	t.Run("a person who is no member is answered as for a team that does not exist", func(t *testing.T) {
		missStatus, missBody := consoleCall(t, outsider, http.MethodGet, "/platform/teams/"+unknownLike(team.ID), "")
		status, body := consoleCall(t, outsider, http.MethodGet, teamPath, "")
		assert.NotEqual(t, http.StatusOK, status, body)
		assert.Equal(t, missStatus, status, body)
		assert.JSONEq(t, missBody, body)

		status, body = consoleCall(t, outsider, http.MethodPatch, teamPath, `{"name":"`+helpers.TeamName()+`"}`)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		status, body = consoleCall(t, outsider, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+platformUser(t)+`"}`)
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		status, body = bearerCall(t, outsiderToken, http.MethodDelete, teamPath, "")
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
	})

	t.Run("a member adds a colleague, who then manages it too", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+colleagueID+`"}`)
		require.Equal(t, http.StatusCreated, status, body)

		status, body = consoleCall(t, colleague, http.MethodGet, teamPath, "")
		require.Equal(t, http.StatusOK, status, body)

		other := platformUser(t)
		status, body = consoleCall(t, colleague, http.MethodPost, teamPath+"/memberships", `{"user_id":"`+other+`"}`)
		require.Equal(t, http.StatusCreated, status, body)
		status, body = consoleCall(t, colleague, http.MethodDelete, teamPath+"/memberships/"+other, "")
		require.Equal(t, http.StatusNoContent, status, body)
	})

	t.Run("a member reaches the team on the platform's path only", func(t *testing.T) {
		customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		status, body := consoleCall(t, creator, http.MethodGet, "/projects/"+customer.ID+"/teams/"+team.ID, "")
		assert.Equal(t, http.StatusNotFound, status, body)
	})

	t.Run("a removed member no longer manages it", func(t *testing.T) {
		status, body := consoleCall(t, creator, http.MethodDelete, teamPath+"/memberships/"+colleagueID, "")
		require.Equal(t, http.StatusNoContent, status, body)
		status, body = consoleCall(t, colleague, http.MethodGet, teamPath, "")
		assert.NotEqual(t, http.StatusOK, status, body)
	})

	// deactivateTeam takes a token, not the Console's cookie: a token issued
	// for the member, with team.delete.
	t.Run("a member deactivates it", func(t *testing.T) {
		token := harness.AccessToken(t, harness.CreateActiveSession(t, platform.ID, creatorID), helpers.APIAudience, "team.delete")
		status, body := bearerCall(t, token, http.MethodDelete, teamPath, "")
		require.Equal(t, http.StatusNoContent, status, body)
		status, body = consoleCall(t, creator, http.MethodGet, teamPath, "")
		assert.NotEqual(t, http.StatusOK, status, body)
	})
}

// TestPlatformTeamCreateStaysOnThePlatform pins that the foothold is the
// platform project's alone: a person with no role in a customer project
// creates no team there.
func TestPlatformTeamCreateStaysOnThePlatform(t *testing.T) {
	t.Parallel()

	customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
	require.NoError(t, err)
	person := platformSessionCookie(t, platformUser(t))
	status, body := consoleCall(t, person, http.MethodPost, "/projects/"+customer.ID+"/teams", `{"name":"`+helpers.TeamName()+`"}`)
	assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
}
