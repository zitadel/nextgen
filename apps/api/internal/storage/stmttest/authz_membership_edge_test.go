//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"time"

	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func edgeFilter(projectID string, setType domain.AuthzSetType, setID string, memberType domain.AuthzMemberType, memberID string) database.Filter[domain.AuthzMembershipEdgeField] {
	return database.And(
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldProjectID), projectID),
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldSetType), setType),
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldSetID), setID),
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldMemberType), memberType),
		database.Equal(database.Col(domain.AuthzMembershipEdgeFieldMemberID), memberID),
	)
}

func TestAuthzMembershipEdgeStatements_UpsertGetDelete(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		teamID := "team-edge-" + uniqueSuffix(t)
		userID := "usr-edge-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Edge User")))

		edge := &domain.AuthzMembershipEdge{
			ProjectID:  projectID,
			MemberType: domain.AuthzMemberTypeUser,
			MemberID:   userID,
			SetType:    domain.AuthzSetTypeTeam,
			SetID:      teamID,
		}
		require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), edge))
		assert.False(t, edge.CreatedAt.IsZero())

		got, err := d.stmts.GetAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdgeKey(projectID, teamID, userID))
		require.NoError(t, err)
		assert.Equal(t, userID, got.MemberID)

		require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), edge))

		listed, err := d.stmts.ListAuthzMembershipEdgesByMember(t.Context(), projectID, domain.AuthzMemberTypeUser, userID)
		require.NoError(t, err)
		require.Len(t, listed, 1)
		assert.Equal(t, teamID, listed[0].SetID)

		require.NoError(t, d.stmts.DeleteAuthzMembershipEdges(t.Context(),
			edgeFilter(projectID, domain.AuthzSetTypeTeam, teamID, domain.AuthzMemberTypeUser, userID)))
		_, err = d.stmts.GetAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdgeKey(projectID, teamID, userID))
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		require.NoError(t, d.stmts.DeleteAuthzMembershipEdges(t.Context(),
			edgeFilter(projectID, domain.AuthzSetTypeTeam, teamID, domain.AuthzMemberTypeUser, userID)))
	})
}

func TestAuthzMembershipEdgeStatements_MissingSetReturnsForeignKeyError(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		err := d.stmts.UpsertAuthzMembershipEdge(t.Context(), &domain.AuthzMembershipEdge{
			ProjectID:  projectID,
			MemberType: domain.AuthzMemberTypeUser,
			MemberID:   "usr-missing-set-" + uniqueSuffix(t),
			SetType:    domain.AuthzSetTypeTeam,
			SetID:      "team-does-not-exist-" + uniqueSuffix(t),
		})
		assert.ErrorIs(t, err, new(database.ForeignKeyError))
	})
}

// DeleteTeamCascadesEdges confirms the set FK (project_id, set_id) → teams uses
// ON DELETE CASCADE on every dialect: hard-deleting the team removes edges.
// Skip team_memberships — their team FKs are RESTRICT/NO ACTION and would block
// the delete before the membership-edge FK is exercised.
func TestAuthzMembershipEdgeStatements_DeleteTeamCascadesEdges(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		teamID := "team-cascade-" + uniqueSuffix(t)
		memberID := "usr-cascade-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
		require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), &domain.AuthzMembershipEdge{
			ProjectID:  projectID,
			MemberType: domain.AuthzMemberTypeUser,
			MemberID:   memberID,
			SetType:    domain.AuthzSetTypeTeam,
			SetID:      teamID,
		}))

		require.NoError(t, d.hardDeleteTeam(t.Context(), projectID, teamID))

		_, err := d.stmts.GetAuthzMembershipEdge(t.Context(),
			domain.NewUserTeamMembershipEdgeKey(projectID, teamID, memberID))
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}

func TestAuthzMembershipEdgeStatements_DeleteByMemberAndSet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		teamA := "team-a-" + uniqueSuffix(t)
		teamB := "team-b-" + uniqueSuffix(t)
		userID := "usr-edge-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamA)))
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamB)))
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Edge User")))

		for _, teamID := range []string{teamA, teamB} {
			require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), &domain.AuthzMembershipEdge{
				ProjectID: projectID, MemberType: domain.AuthzMemberTypeUser, MemberID: userID,
				SetType: domain.AuthzSetTypeTeam, SetID: teamID,
			}))
		}

		require.NoError(t, d.stmts.DeleteAuthzMembershipEdges(t.Context(), database.And(
			database.Equal(database.Col(domain.AuthzMembershipEdgeFieldProjectID), projectID),
			database.Equal(database.Col(domain.AuthzMembershipEdgeFieldSetType), domain.AuthzSetTypeTeam),
			database.Equal(database.Col(domain.AuthzMembershipEdgeFieldSetID), teamA),
		)))
		_, err := d.stmts.GetAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdgeKey(projectID, teamA, userID))
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		_, err = d.stmts.GetAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdgeKey(projectID, teamB, userID))
		require.NoError(t, err)

		require.NoError(t, d.stmts.DeleteAuthzMembershipEdges(t.Context(), database.And(
			database.Equal(database.Col(domain.AuthzMembershipEdgeFieldProjectID), projectID),
			database.Equal(database.Col(domain.AuthzMembershipEdgeFieldMemberType), domain.AuthzMemberTypeUser),
			database.Equal(database.Col(domain.AuthzMembershipEdgeFieldMemberID), userID),
		)))
		_, err = d.stmts.GetAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdgeKey(projectID, teamB, userID))
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}

func TestAuthzMembershipEdgeStatements_HasActiveTeamAdmin(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		teamID := "team-members-" + uniqueSuffix(t)
		otherTeamID := "team-other-" + uniqueSuffix(t)
		lifecycleTeamID := "team-lifecycle-" + uniqueSuffix(t)
		for _, id := range []string{teamID, otherTeamID, lifecycleTeamID} {
			require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, id)))
		}
		has := func(teamID string) bool {
			t.Helper()
			got, err := d.stmts.HasActiveTeamAdmin(t.Context(), projectID, teamID)
			require.NoError(t, err)
			return got
		}
		assert.False(t, has(teamID), "a team without admins")

		member := newTestUser(t, projectID, schemaURL, "usr-member-"+uniqueSuffix(t), "member-"+uniqueSuffix(t)+"@example.com", "Member")
		member.LifecycleOwnerTeamID = &lifecycleTeamID
		require.NoError(t, d.stmts.CreateUser(t.Context(), member))
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewTeamAdminAssignment(projectID, otherTeamID, member.ID)))
		assert.False(t, has(teamID), "another team's admin")

		require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdge(projectID, teamID, member.ID)))
		assert.False(t, has(teamID), "a plain member is no admin (ADR 099 §2)")

		viewer := domain.NewTeamRoleAssignment(projectID, teamID, member.ID, domain.ProjectRoleViewer)
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), viewer))
		assert.False(t, has(teamID), "a team viewer is no admin")

		// The other team's admin row is that user's; an expired role on this
		// team counts for nothing.
		lapsedUser := newTestUser(t, projectID, schemaURL, "usr-lapsed-"+uniqueSuffix(t), "lapsed-"+uniqueSuffix(t)+"@example.com", "Lapsed")
		require.NoError(t, d.stmts.CreateUser(t.Context(), lapsedUser))
		lapsed := domain.NewTeamAdminAssignment(projectID, teamID, lapsedUser.ID)
		past := time.Now().Add(-time.Hour)
		lapsed.ExpiresAt = &past
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), lapsed))
		assert.False(t, has(teamID), "an expired team admin role")

		admin := domain.NewTeamAdminAssignment(projectID, teamID, member.ID)
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), admin))
		assert.True(t, has(teamID), "an active user's team admin role")

		// Deactivating the team that owns the user's lifecycle deactivates
		// the user (ADR 024).
		_, err := d.stmts.DeactivateTeam(t.Context(), projectID, lifecycleTeamID)
		require.NoError(t, err)
		assert.False(t, has(teamID), "a deactivated user is no active admin")
	})
}
