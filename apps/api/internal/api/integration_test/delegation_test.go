//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// A project admin trusts an issuer with a Cross App Access connection, finds what a
// client holds for a person under it, and revokes it; a new revision of the
// connection, such as one that turns it off, revokes the rest. The test
// stores delegations as the grant does; the grant itself is in
// platform_idjag_test.go.
func TestIDJAGConnectionAndDelegationsAPI(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	issuer := "https://identity.anthropic.com/issuers/" + helpers.RandString(10)
	slug := "claude-" + strings.ToLower(helpers.RandString(8))

	publish := func(t *testing.T, slug, issuer string, enabled bool) api.PublishConnectionRes {
		t.Helper()
		res, err := f.client.PublishConnection(t.Context(), &api.PublishConnectionRequest{Connection: api.Connection{
			Slug:        slug,
			DisplayName: "Claude",
			IDJag: api.NewOptConnectionIDJag(api.ConnectionIDJag{
				Issuer:  issuer,
				Domains: []string{"example.com"},
				Enabled: api.NewOptBool(enabled),
			}),
		}}, api.PublishConnectionParams{ProjectID: api.ProjectID(f.project.ID)})
		require.NoError(t, err)
		return res
	}

	created, ok := publish(t, slug, issuer, true).(*api.PublishConnectionCreated)
	require.True(t, ok, "a Cross App Access connection is published like any other")
	connectionID := string(created.ID)

	taken, ok := publish(t, "other-"+slug, issuer, true).(*api.PublishConnectionConflict)
	require.True(t, ok, "a second connection of the same issuer is refused")
	assert.Equal(t, api.ConnIssuerTakenPublishConnectionConflict, taken.Type)

	stmts := harness.EnsureServiceDB(t).Statements()
	grant := func(t *testing.T) string {
		t.Helper()
		delegation := &domain.Delegation{
			ProjectID: f.project.ID, Type: domain.DelegationTypeIDJAG, UserID: f.userID, IDPConnectionID: connectionID,
			ClientID: "https://claude.ai/oauth/mcp-oauth-client-metadata", Grantor: f.userID,
			Resource: "https://zitadel.example/api/v1/mcp", Scopes: []string{"project.read"},
			Issuer: issuer, ExpiresAt: time.Now().Add(time.Hour),
		}
		require.NoError(t, stmts.CreateDelegation(t.Context(), delegation))
		return delegation.ID
	}
	first, second := grant(t), grant(t)

	equals := func(field api.DelegationFilterField, value api.FilterValue) api.QueryDelegationsRequestFilterItem {
		return api.QueryDelegationsRequestFilterItem{Field: field, Value: api.NewOptFilterValue(value), Operation: api.FilterOperationEquals}
	}
	active := func(t *testing.T) []string {
		t.Helper()
		res, err := f.client.QueryDelegations(t.Context(), &api.QueryDelegationsRequest{Filter: []api.QueryDelegationsRequestFilterItem{
			equals(api.DelegationFilterFieldUserID, api.NewStringFilterValue(f.userID)),
			equals(api.DelegationFilterFieldConnectionID, api.NewStringFilterValue(connectionID)),
			equals(api.DelegationFilterFieldActive, api.NewBoolFilterValue(true)),
		}}, api.QueryDelegationsParams{ProjectID: api.ProjectID(f.project.ID)})
		require.NoError(t, err)
		page, ok := res.(*api.QueryDelegationsResponse)
		require.True(t, ok, "%#v", res)
		ids := []string{}
		for _, d := range page.Delegations {
			assert.Equal(t, api.DelegationTypeIDJag, d.Type)
			assert.Equal(t, connectionID, d.ConnectionID)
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

	_, ok = publish(t, slug, issuer, false).(*api.PublishConnectionOK)
	require.True(t, ok, "turning the connection off is a new revision")
	assert.Empty(t, active(t), "a new revision revokes what the connection granted")
	assert.Equal(t, domain.DelegationRevokedReasonIDPRevised, reasonOf(t, second))

	_, ok = publish(t, slug, issuer, true).(*api.PublishConnectionOK)
	require.True(t, ok)
	third := grant(t)
	_, ok = publish(t, slug, "https://identity.anthropic.com/issuers/"+helpers.RandString(10), true).(*api.PublishConnectionBadRequest)
	require.True(t, ok, "the issuer is fixed for the life of the connection")
	assert.Equal(t, []string{third}, active(t), "a refused revision revokes nothing")

	unknown, err := f.client.GetDelegation(t.Context(), api.GetDelegationParams{DelegationID: "dlg_missing", ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	assert.IsType(t, &api.GetDelegationNotFound{}, unknown)

	bad, err := f.client.QueryDelegations(t.Context(), &api.QueryDelegationsRequest{Filter: []api.QueryDelegationsRequestFilterItem{
		equals(api.DelegationFilterFieldActive, api.NewStringFilterValue("yes")),
	}}, api.QueryDelegationsParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	assert.IsType(t, &api.BadRequestResponse{}, bad, "active takes a boolean")
}
