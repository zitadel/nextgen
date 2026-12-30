//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	storageproject "github.com/zitadel/nextgen/internal/storage/project"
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

// projectWithRowsToPurge is a project with a row in the tables the purge
// empties in batches whose foreign keys give them an order.
type projectWithRowsToPurge struct {
	id, tokenID string
	sso         *domain.SSOState
}

func newProjectWithRowsToPurge(t *testing.T, stmts service.AllStatements) projectWithRowsToPurge {
	t.Helper()
	projectID, schemaURL := ensureUserTestProject(t, stmts)
	teamID := "team-pp-" + uniqueSuffix(t)
	require.NoError(t, stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
	var userID string
	for range 2 {
		userID = "usr-pp-" + uniqueSuffix(t)
		user := newTestUser(t, projectID, schemaURL, userID, userID+"@example.com", "Member")
		user.LifecycleOwnerTeamID = &teamID
		require.NoError(t, stmts.CreateUser(t.Context(), user))
		require.NoError(t, stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: projectID, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusActive,
		}))
	}
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(projectID, teamID)))
	require.NoError(t, stmts.CreateRefreshGrant(t.Context(), &domain.RefreshGrant{
		ProjectID: projectID, TokenID: "tkn_first", ClientID: "client_1", UserID: userID,
		SessionID: "sess_1", ExpiresAt: authRequestNow(),
	}))
	oidcSession := "oidc_1"
	token := &domain.Token{ProjectID: projectID, UserID: userID, Type: domain.TokenTypeOIDCAccessToken, OIDCSessionID: &oidcSession}
	require.NoError(t, stmts.CreateToken(t.Context(), token))
	attempt := createBareAttempt(t, stmts, projectID)
	return projectWithRowsToPurge{id: projectID, tokenID: token.TokenID, sso: issueSSOState(t, stmts, projectID, attempt.ID)}
}

// A marked project is gone for every read, while its rows are still there.
func TestProjectStatements_MarkProjectDeleted(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		project := newProjectWithRowsToPurge(t, d.stmts)
		noRow := new(database.NoRowFoundError)
		isDeleted := func() bool {
			deleted, err := d.stmts.IsProjectDeleted(t.Context(), project.id)
			require.NoError(t, err)
			return deleted
		}
		_, err := d.stmts.GetTokenByID(t.Context(), project.id, project.tokenID)
		require.NoError(t, err)
		_, _, err = d.stmts.GetTokenWithSession(t.Context(), project.id, project.tokenID)
		require.NoError(t, err)
		assert.False(t, isDeleted())

		marked, err := d.stmts.MarkProjectDeleted(t.Context(), project.id)
		require.NoError(t, err)
		assert.True(t, marked)
		assert.True(t, isDeleted())
		again, err := d.stmts.MarkProjectDeleted(t.Context(), project.id)
		require.NoError(t, err)
		assert.False(t, again, "a project is deleted once")

		for name, read := range map[string]func() error{
			"GetProjectByID": func() error { _, err := d.stmts.GetProjectByID(t.Context(), project.id); return err },
			"GetProject": func() error {
				_, err := d.stmts.GetProject(t.Context(), project.id, service.ProjectQueryOptions{OwningTeam: true})
				return err
			},
			"LockProject":       func() error { return d.stmts.LockProject(t.Context(), project.id) },
			"LockAndGetProject": func() error { _, err := d.stmts.LockAndGetProject(t.Context(), project.id); return err },
			"UpdateProject": func() error {
				return d.stmts.UpdateProject(t.Context(), &domain.Project{ID: project.id, Name: "renamed"})
			},
			"SetProjectPasswordHashPolicy": func() error {
				return d.stmts.SetProjectPasswordHashPolicy(t.Context(), project.id, nil)
			},
			"SetProjectPasskeyDomain": func() error {
				return d.stmts.SetProjectPasskeyDomain(t.Context(), project.id, "example.com")
			},
			"SetProjectLinkTarget": func() error {
				return d.stmts.SetProjectLinkTarget(t.Context(), project.id, nil)
			},
			"GetPrimaryRuntime": func() error { _, _, _, err := d.stmts.GetPrimaryRuntime(t.Context(), project.id); return err },
			"GetTokenByID":      func() error { _, err := d.stmts.GetTokenByID(t.Context(), project.id, project.tokenID); return err },
			"GetTokenWithSession": func() error {
				_, _, err := d.stmts.GetTokenWithSession(t.Context(), project.id, project.tokenID)
				return err
			},
		} {
			assert.ErrorIs(t, read(), noRow, name)
		}
		_, err = d.stmts.ConsumeSSOState(t.Context(), project.id, domain.HashSecret(project.sso.State), project.sso.BindingNonce)
		require.ErrorIs(t, err, domain.ErrSSOStateInvalid())

		listed, err := d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{
			Filter:     database.Equal(database.Col(domain.ProjectFieldID), project.id),
			Pagination: database.Page[domain.ProjectField]{Limit: 1},
		})
		require.NoError(t, err)
		assert.Empty(t, listed.Items)
	})
}

// The purge empties the large tables a batch at a time and leaves every other
// project alone.
func TestProjectStatements_PurgeDeletedProject(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		live, deleted := newProjectWithRowsToPurge(t, d.stmts), newProjectWithRowsToPurge(t, d.stmts)
		_, err := d.stmts.MarkProjectDeleted(t.Context(), deleted.id)
		require.NoError(t, err)
		waiting, err := d.stmts.ListDeletedProjectIDs(t.Context())
		require.NoError(t, err)
		assert.Contains(t, waiting, deleted.id)
		assert.NotContains(t, waiting, live.id)

		untouched, err := d.stmts.DeleteDeletedProjectRows(t.Context(), live.id, 100)
		require.NoError(t, err)
		assert.Zero(t, untouched)

		batches := 0
		for {
			n, err := d.stmts.DeleteDeletedProjectRows(t.Context(), deleted.id, 1)
			require.NoError(t, err)
			if n == 0 {
				break
			}
			assert.Equal(t, int64(1), n)
			batches++
		}
		assert.Greater(t, batches, 1)
		_, err = d.stmts.GetResourceScope(t.Context(), domain.ResourceKindProject, deleted.id)
		require.ErrorIs(t, err, new(database.NoRowFoundError))

		gone, err := d.stmts.DeleteProjectByID(t.Context(), deleted.id)
		require.NoError(t, err)
		assert.True(t, gone)
		_, err = d.stmts.GetTokenByID(t.Context(), live.id, live.tokenID)
		require.NoError(t, err)
	})
}

// Every table the purge names exists with a project_id, and a table a request
// wrote after its batch is deleted with the project's row.
func TestPurgeTakesRowsWrittenAfterTheBatches(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		columns, err := d.liveNullability(t.Context())
		require.NoError(t, err)
		for _, table := range storageproject.PurgedInBatches {
			assert.Contains(t, columns[table], "project_id", table)
		}

		project := newProjectWithRowsToPurge(t, d.stmts)
		_, err = d.stmts.MarkProjectDeleted(t.Context(), project.id)
		require.NoError(t, err)
		_, err = d.stmts.DeleteDeletedProjectRows(t.Context(), project.id, 1000)
		require.NoError(t, err)
		late := createBareAttempt(t, d.stmts, project.id)
		_, err = d.stmts.DeleteProjectByID(t.Context(), project.id)
		require.NoError(t, err)
		_, err = d.stmts.GetAuthAttemptByID(t.Context(), project.id, late.ID)
		require.Error(t, err)
	})
}
