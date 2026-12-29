//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// tablesOutlivingProjects name a project without belonging to it.
var tablesOutlivingProjects = []string{
	"events",      // the audit trail outlives the project it is about (ADR 048)
	"event_sinks", // the deployment's own configuration, written at start-up
	// how far a sink got in those events: the retention purge deletes it
	"event_sink_cursors",
}

// Deleting a project is one DELETE of its row, so a project-scoped table that
// no chain of cascades ties to projects keeps the deleted project's rows.
func TestEveryProjectScopedTableCascadesFromProjects(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		columns, err := d.liveNullability(t.Context())
		require.NoError(t, err)
		parents, err := d.cascadingParents(t.Context())
		require.NoError(t, err)

		cascades := map[string]bool{"projects": true}
		for grew := true; grew; {
			grew = false
			for table, from := range parents {
				if !cascades[table] && slices.ContainsFunc(from, func(parent string) bool { return cascades[parent] }) {
					cascades[table], grew = true, true
				}
			}
		}

		scoped := 0
		for table, cols := range columns {
			if _, ok := cols["project_id"]; !ok || slices.Contains(tablesOutlivingProjects, table) {
				continue
			}
			scoped++
			assert.True(t, cascades[table], "%s has a project_id, but deleting the project leaves its rows", table)
		}
		assert.NotZero(t, scoped)
	})
}

// A team is held by its members and by the users it owns (ON DELETE
// RESTRICT), which must not hold the project that goes with all of them.
func TestProjectStatements_DeleteWithTeamMembersAndOwnedUsers(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		teamID, userID := "team-pd-"+uniqueSuffix(t), "usr-pd-"+uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
		user := newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Member")
		user.LifecycleOwnerTeamID = &teamID
		require.NoError(t, d.stmts.CreateUser(t.Context(), user))
		require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: projectID, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusActive,
		}))

		deleted, err := d.stmts.DeleteProjectByID(t.Context(), projectID)
		require.NoError(t, err)
		assert.True(t, deleted)

		_, err = d.stmts.GetProjectByID(t.Context(), projectID)
		require.ErrorIs(t, err, new(database.NoRowFoundError))
		_, err = d.stmts.GetTeamMembership(t.Context(), projectID, teamID, userID)
		require.ErrorIs(t, err, new(database.NoRowFoundError))

		again, err := d.stmts.DeleteProjectByID(t.Context(), projectID)
		require.NoError(t, err)
		assert.False(t, again)
	})
}
