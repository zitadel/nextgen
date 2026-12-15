//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// LockActiveTeamAdmins lists, in user id order, the team's members who are
// active users with an active membership and an unrevoked, unexpired
// team.admin on that team, and counts the team's active memberships.
func TestTeamMembershipStatements_LockActiveTeamAdmins(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		teamID := "team-admins-" + suffix
		require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: teamID, Name: teamID}))

		member := func(name string) string {
			t.Helper()
			id := "usr-admins-" + name + "-" + suffix
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, id, id+"@example.com", name)))
			require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
				ProjectID: home, TeamID: teamID, UserID: id, Status: domain.MembershipStatusActive,
			}))
			return id
		}
		admin := func(name string) (string, *domain.AuthzAssignment) {
			t.Helper()
			id := member(name)
			a := domain.NewTeamRoleAssignment(home, teamID, id, domain.ProjectRoleAdmin)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), a))
			return id, a
		}

		second, _ := admin("b")
		first, _ := admin("a")
		deactivated, _ := admin("deactivated")
		require.NoError(t, d.stmts.DeactivateUser(t.Context(), home, deactivated))
		_, revoked := admin("revoked")
		require.NoError(t, d.stmts.RevokeAuthzAssignment(t.Context(), home, revoked.ID))
		expiredID := member("expired")
		expired := domain.NewTeamRoleAssignment(home, teamID, expiredID, domain.ProjectRoleAdmin)
		past := time.Now().Add(-time.Hour).UTC()
		expired.ExpiresAt = &past
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), expired))
		removed, _ := admin("removed")
		_, err := d.stmts.UpdateTeamMembershipStatus(t.Context(), home, teamID, removed, domain.MembershipStatusRemoved)
		require.NoError(t, err)
		member("plain")
		elsewhere := "team-admins-other-" + suffix
		require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: elsewhere, Name: elsewhere}))
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewTeamRoleAssignment(home, elsewhere, member("other"), domain.ProjectRoleAdmin)))

		admins, members, err := d.stmts.LockActiveTeamAdmins(t.Context(), home, teamID)
		require.NoError(t, err)
		assert.Equal(t, []string{first, second}, admins, "only active admins of active users, in user id order")
		assert.Equal(t, 6, members, "every active membership: deactivating a user removed theirs")

		none, count, err := d.stmts.LockActiveTeamAdmins(t.Context(), home, "team-admins-missing-"+suffix)
		require.NoError(t, err)
		assert.Empty(t, none)
		assert.Zero(t, count)
	})
}
