//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/domain"
)

// TestDelegationsAPI is the 2 a.m. step of the agent story: a project admin
// finds what an agent holds for a person, revokes it, and the whole chain
// below it ends with it.
func TestDelegationsAPI(t *testing.T) {
	t.Parallel()
	f := newSignInFixture(t)
	deployAgentShop(t, f.project.ID)
	subject := webSignIn(t, f)

	resp, body := agentToken(t, f, agentShopAgent, exchangeForm(subject, nil))
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	acting := body["access_token"].(string)
	rootID := claimsOf(t, acting).DelegationID
	resp, body = agentToken(t, f, agentShopAgent, exchangeForm(acting, nil))
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	childID := claimsOf(t, body["access_token"].(string)).DelegationID

	query := func(t *testing.T, filter ...api.QueryDelegationsRequestFilterItem) []api.Delegation {
		t.Helper()
		res, err := f.client.ListDelegations(t.Context(), &api.QueryDelegationsRequest{Filter: filter},
			api.ListDelegationsParams{ProjectID: api.ProjectID(f.project.ID)})
		require.NoError(t, err)
		page, ok := res.(*api.QueryDelegationsResponse)
		require.True(t, ok, "%#v", res)
		return page.Delegations
	}
	equals := func(field api.DelegationFilterField, value api.FilterValue) api.QueryDelegationsRequestFilterItem {
		return api.QueryDelegationsRequestFilterItem{Field: field, Value: api.NewOptFilterValue(value), Operation: api.FilterOperationEquals}
	}
	ids := func(ds []api.Delegation) []string {
		out := make([]string, 0, len(ds))
		for _, d := range ds {
			out = append(out, string(d.ID))
		}
		return out
	}

	byAgent := query(t,
		equals(api.DelegationFilterFieldUserID, api.NewStringFilterValue(f.userID)),
		equals(api.DelegationFilterFieldClientID, api.NewStringFilterValue(agentShopAgent)),
		equals(api.DelegationFilterFieldActive, api.NewBoolFilterValue(true)),
	)
	assert.ElementsMatch(t, []string{rootID, childID}, ids(byAgent), "the agent's chain for the person")
	for _, d := range byAgent {
		assert.Equal(t, api.DelegationTypeExchange, d.Type)
		assert.Equal(t, f.userID, d.Grantor)
		assert.True(t, d.Active)
	}

	got, err := f.client.GetDelegation(t.Context(), api.GetDelegationParams{DelegationID: api.DelegationID(childID), ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	child, ok := got.(*api.Delegation)
	require.True(t, ok, "%#v", got)
	parent, set := child.ParentID.Get()
	require.True(t, set)
	assert.Equal(t, rootID, string(parent))

	revoked, err := f.client.RevokeDelegation(t.Context(), api.RevokeDelegationParams{DelegationID: api.DelegationID(rootID), ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	root, ok := revoked.(*api.Delegation)
	require.True(t, ok, "%#v", revoked)
	assert.False(t, root.Active)
	reason, _ := root.RevokedReason.Get()
	assert.Equal(t, domain.DelegationRevokedReasonAdmin, reason)

	got, err = f.client.GetDelegation(t.Context(), api.GetDelegationParams{DelegationID: api.DelegationID(childID), ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	child = got.(*api.Delegation)
	assert.False(t, child.Active, "revoking the root ends the chain")
	reason, _ = child.RevokedReason.Get()
	assert.Equal(t, domain.DelegationRevokedReasonParent, reason)

	assert.Empty(t, ids(query(t,
		equals(api.DelegationFilterFieldClientID, api.NewStringFilterValue(agentShopAgent)),
		equals(api.DelegationFilterFieldActive, api.NewBoolFilterValue(true)),
	)), "nothing the agent holds is active")

	resp, body = agentToken(t, f, agentShopAgent, exchangeForm(acting, nil))
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
	assert.Equal(t, "invalid_grant", body["error"])

	missing, err := f.client.GetDelegation(t.Context(), api.GetDelegationParams{DelegationID: "dlg_missing", ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	assert.IsType(t, &api.GetDelegationNotFound{}, missing)

	bad, err := f.client.ListDelegations(t.Context(), &api.QueryDelegationsRequest{Filter: []api.QueryDelegationsRequestFilterItem{
		equals(api.DelegationFilterFieldActive, api.NewStringFilterValue("yes")),
	}}, api.ListDelegationsParams{ProjectID: api.ProjectID(f.project.ID)})
	require.NoError(t, err)
	assert.IsType(t, &api.ListDelegationsBadRequest{}, bad, "active takes a boolean")
}
