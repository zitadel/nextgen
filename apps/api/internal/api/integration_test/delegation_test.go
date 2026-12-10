//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// A project admin trusts an issuer for a team, finds what a client holds
// for a person under it, and revokes it; turning the issuer off, replacing
// it, removing the member and deactivating the team revoke the rest. The ID-JAG grant that creates delegations
// is not served yet, so the test stores them as the grant will.
func TestTrustedIssuerAndDelegationsAPI(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: f.project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	other, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{ProjectID: f.project.ID, Name: helpers.TeamName()})
	require.NoError(t, err)
	issuer := "https://identity.anthropic.com/issuers/" + helpers.RandString(10)

	set := func(t *testing.T, teamID, issuer string, enabled bool) api.SetTeamTrustedIssuerRes {
		t.Helper()
		res, err := f.client.SetTeamTrustedIssuer(t.Context(), &api.SetTeamTrustedIssuerRequest{Issuer: issuer, Enabled: api.NewOptBool(enabled)},
			api.SetTeamTrustedIssuerParams{TeamID: api.TeamID(teamID)})
		require.NoError(t, err)
		return res
	}

	missing, err := f.client.GetTeamTrustedIssuer(t.Context(), api.GetTeamTrustedIssuerParams{TeamID: api.TeamID(team.ID)})
	require.NoError(t, err)
	assert.IsType(t, &api.GetTeamTrustedIssuerNotFound{}, missing, "a team trusts no issuer until one is set")

	trusted, ok := set(t, team.ID, issuer, true).(*api.TeamTrustedIssuer)
	require.True(t, ok)
	assert.Equal(t, issuer, trusted.Issuer)
	assert.Equal(t, team.ID, trusted.TenantID)
	assert.True(t, trusted.Enabled)

	assert.IsType(t, &api.SetTeamTrustedIssuerConflict{}, set(t, other.ID, issuer, true), "an issuer is trusted by one team of a project")

	stmts := harness.EnsureServiceDB(t).Statements()
	grant := func(t *testing.T, issuer string) string {
		t.Helper()
		delegation := &domain.Delegation{
			ProjectID: f.project.ID, Type: domain.DelegationTypeIDJAG, UserID: f.userID, TeamID: team.ID,
			ClientID: "https://claude.ai/oauth/mcp-oauth-client-metadata", Grantor: f.userID,
			Resource: "https://zitadel.example/api/v1/mcp", Scopes: []string{"project.read"},
			Issuer: issuer, ExpiresAt: time.Now().Add(time.Hour),
		}
		require.NoError(t, stmts.CreateDelegation(t.Context(), delegation))
		return delegation.ID
	}
	first, second := grant(t, issuer), grant(t, issuer)

	equals := func(field api.DelegationFilterField, value api.FilterValue) api.QueryDelegationsRequestFilterItem {
		return api.QueryDelegationsRequestFilterItem{Field: field, Value: api.NewOptFilterValue(value), Operation: api.FilterOperationEquals}
	}
	active := func(t *testing.T) []string {
		t.Helper()
		res, err := f.client.QueryDelegations(t.Context(), &api.QueryDelegationsRequest{Filter: []api.QueryDelegationsRequestFilterItem{
			equals(api.DelegationFilterFieldUserID, api.NewStringFilterValue(f.userID)),
			equals(api.DelegationFilterFieldActive, api.NewBoolFilterValue(true)),
		}}, api.QueryDelegationsParams{ProjectID: api.ProjectID(f.project.ID)})
		require.NoError(t, err)
		page, ok := res.(*api.QueryDelegationsResponse)
		require.True(t, ok, "%#v", res)
		ids := []string{}
		for _, d := range page.Delegations {
			assert.Equal(t, api.DelegationTypeIDJag, d.Type)
			assert.Equal(t, team.ID, d.TeamID)
			ids = append(ids, string(d.ID))
		}
		return ids
	}
	assert.ElementsMatch(t, []string{first, second}, active(t))

	revoked, err := f.client.RevokeDelegation(t.Context(), api.RevokeDelegationParams{DelegationID: api.DelegationID(first), ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	delegation, ok := revoked.(*api.Delegation)
	require.True(t, ok, "%#v", revoked)
	assert.False(t, delegation.Active)
	reason, _ := delegation.RevokedReason.Get()
	assert.Equal(t, domain.DelegationRevokedReasonAdmin, reason)
	assert.Equal(t, []string{second}, active(t))

	off, ok := set(t, team.ID, issuer, false).(*api.TeamTrustedIssuer)
	require.True(t, ok)
	assert.False(t, off.Enabled)
	assert.Empty(t, active(t), "turning the issuer off revokes what it granted")
	got, err := f.client.GetDelegation(t.Context(), api.GetDelegationParams{DelegationID: api.DelegationID(second), ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	reason, _ = got.(*api.Delegation).RevokedReason.Get()
	assert.Equal(t, domain.DelegationRevokedReasonIssuerDisabled, reason)

	reasonOf := func(t *testing.T, id string) string {
		t.Helper()
		got, err := f.client.GetDelegation(t.Context(), api.GetDelegationParams{DelegationID: api.DelegationID(id), ProjectID: api.ProjectID(f.project.ID)})
		require.NoError(t, err)
		delegation, ok := got.(*api.Delegation)
		require.True(t, ok, "%#v", got)
		assert.False(t, delegation.Active)
		reason, _ := delegation.RevokedReason.Get()
		return reason
	}

	// A team that turned its issuer off does not hold it from another.
	borrowed, ok := set(t, other.ID, issuer, true).(*api.TeamTrustedIssuer)
	require.True(t, ok, "an issuer turned off is free for another team")
	assert.True(t, borrowed.Enabled)
	assert.IsType(t, &api.SetTeamTrustedIssuerConflict{}, set(t, team.ID, issuer, true), "and is taken while that team has it on")
	set(t, other.ID, issuer, false)

	set(t, team.ID, issuer, true)
	third := grant(t, issuer)
	set(t, team.ID, "https://identity.anthropic.com/issuers/"+helpers.RandString(10), true)
	assert.Equal(t, domain.DelegationRevokedReasonIssuerDisabled, reasonOf(t, third), "replacing the issuer revokes what the old one granted")

	teams := harness.EnsureTeamService(t)
	_, err = teams.AddMember(t.Context(), service.AddTeamMemberInput{ProjectID: f.project.ID, TeamID: team.ID, UserID: f.userID})
	require.NoError(t, err)
	fourth := grant(t, issuer)
	require.NoError(t, teams.RemoveMember(t.Context(), f.project.ID, team.ID, f.userID))
	assert.Equal(t, domain.DelegationRevokedReasonMemberRemoved, reasonOf(t, fourth), "removing the member revokes the member's delegations")

	fifth := grant(t, issuer)
	require.NoError(t, teams.Delete(t.Context(), f.project.ID, team.ID))
	assert.Equal(t, domain.DelegationRevokedReasonTeamDeactivated, reasonOf(t, fifth), "deactivating the team revokes its delegations")
	gone, err := f.client.GetTeamTrustedIssuer(t.Context(), api.GetTeamTrustedIssuerParams{TeamID: api.TeamID(team.ID)})
	require.NoError(t, err)
	assert.IsType(t, &api.GetTeamTrustedIssuerNotFound{}, gone, "a deactivated team trusts no issuer")

	unknown, err := f.client.GetDelegation(t.Context(), api.GetDelegationParams{DelegationID: "dlg_missing", ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	assert.IsType(t, &api.GetDelegationNotFound{}, unknown)

	bad, err := f.client.QueryDelegations(t.Context(), &api.QueryDelegationsRequest{Filter: []api.QueryDelegationsRequestFilterItem{
		equals(api.DelegationFilterFieldActive, api.NewStringFilterValue("yes")),
	}}, api.QueryDelegationsParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	assert.IsType(t, &api.QueryDelegationsBadRequest{}, bad, "active takes a boolean")
}
