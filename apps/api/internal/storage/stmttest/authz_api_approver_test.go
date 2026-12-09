//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestAuthzResolver_APIApprover holds the approver relation on an API in
// every dialect: a user granted it directly and a member of a team granted it
// may approve for that API, and nobody may approve for an API they hold no
// grant on.
func TestAuthzResolver_APIApprover(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		user := func(name string) string {
			return newPrincipalUser(t, d.stmts, projectID, schemaURL, "user_ap_"+name+"_"+suffix)
		}
		alice, bob, stranger := user("alice"), user("bob"), user("stranger")
		team := "team_ap_" + suffix
		require.NoError(t, d.stmts.CreateTeam(ctx, newTestTeam(projectID, team)))
		require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(ctx, domain.NewUserTeamMembershipEdge(projectID, team, bob)))

		const shop, other = "https://shop.example/mcp", "https://other.example/mcp"
		scope := domain.NewResourceAssignmentScope(shop)
		require.NoError(t, d.stmts.CreateAuthzAssignment(ctx,
			newTestAssignment(projectID, "", domain.AuthzPrincipalTypeUser, alice, "api", "approver", scope)))
		require.NoError(t, d.stmts.CreateAuthzAssignment(ctx,
			newTestAssignment(projectID, "", domain.AuthzPrincipalTypeTeam, team, "api", "approver", scope)))

		approves := func(userID, api string) bool {
			t.Helper()
			dec, err := resolver.New().Check(ctx, d.stmts, resolver.Request{
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: userID,
				ProjectID: projectID, HomeProjectID: projectID,
				ObjectType: "api", Relation: "approver", ResourceID: api,
			})
			require.NoError(t, err)
			return dec == resolver.DecisionAllow
		}

		assert.True(t, approves(alice, shop), "a user granted approver")
		assert.True(t, approves(bob, shop), "a member of a team granted approver")
		assert.False(t, approves(stranger, shop), "a user holding no grant")
		assert.False(t, approves(alice, other), "another API")
		assert.False(t, approves(bob, other), "another API, through the team")

		require.NoError(t, d.stmts.DeactivateUser(ctx, projectID, alice))
		assert.False(t, approves(alice, shop), "a deactivated user approves nothing")
	})
}
