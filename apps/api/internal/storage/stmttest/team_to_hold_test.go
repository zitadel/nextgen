//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A create that names a team, and one that takes the person's personal team,
// hold the team active until the grant commits. A deletion of the team that
// overlaps waits for it and is refused, for the team owns a project; one that
// came first is waited for, and the create is refused. Either way no project
// is owned by a deactivated team.
func TestPlatformAccess_TeamToHoldHoldsOffATeamDeletion(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		access := service.NewPlatformAccess(home)
		db := service.NewPool(d.pool)
		teams := service.NewTeamService(db)

		for _, tt := range []struct {
			name     string
			personal bool
			gone     error
		}{
			{name: "a named team", gone: domain.ErrTeamNotFound()},
			{name: "the personal team", personal: true, gone: domain.ErrPersonalTeamNotActive(string(domain.MembershipStatusRemoved))},
		} {
			setUp := func(t *testing.T) (userID, teamID, named, project string) {
				t.Helper()
				suffix := uniqueSuffix(t)
				userID, teamID = "usr-hold-"+suffix, "team-hold-"+suffix
				require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "hold")))
				if tt.personal {
					require.NoError(t, service.NewPersonalTeamService(db, home).EnsurePersonalTeam(t.Context(), home, userID))
					team, err := d.stmts.GetPersonalTeamForUser(t.Context(), home, userID)
					require.NoError(t, err)
					teamID = team.ID
				} else {
					require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: teamID, Name: "hold " + suffix}))
					require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdge(home, teamID, userID)))
					require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewTeamAdminAssignment(home, teamID, userID)))
					named = teamID
				}
				return userID, teamID, named, ensureProject(t, d.stmts)
			}
			// hold is the create's and the claim's own order: the team, then
			// the grant that has it own the project.
			hold := func(ctx context.Context, stmts service.AllStatements, userID, named, project string) error {
				team, err := access.TeamToHold(ctx, stmts, userID, named)
				if err != nil {
					return err
				}
				return stmts.CreateAuthzAssignment(ctx, domain.NewClaimTeamAssignment(project, team.ID))
			}

			t.Run(tt.name+", the create first", func(t *testing.T) {
				userID, teamID, named, project := setUp(t)
				err := waitsForCommit(t, d,
					func(ctx context.Context, stmts service.AllStatements) error {
						return hold(ctx, stmts, userID, named, project)
					},
					func(ctx context.Context) error { return teams.Delete(ctx, home, teamID) })
				require.ErrorIs(t, err, domain.ErrTeamOwnsProject())

				team, err := d.stmts.GetTeamByID(t.Context(), home, teamID)
				require.NoError(t, err)
				assert.Equal(t, domain.TeamStatusActive, team.Status)
			})

			t.Run(tt.name+", the deletion first", func(t *testing.T) {
				userID, teamID, named, project := setUp(t)
				err := waitsForCommit(t, d,
					func(ctx context.Context, stmts service.AllStatements) error {
						_, err := stmts.DeactivateTeamCascade(ctx, home, teamID)
						return err
					},
					func(ctx context.Context) error {
						return d.pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
							return hold(ctx, tx.Statements(), userID, named, project)
						})
					})
				require.ErrorIs(t, err, tt.gone)

				_, err = d.stmts.GetActiveOwningTeamGrant(t.Context(), project)
				assert.ErrorIs(t, err, new(database.NoRowFoundError), "nothing owns the project")
			})
		}
	})
}

// HoldableTeams names each active team the person sees once, with whether
// they admin it, read in more than one page.
func TestPlatformAccess_HoldableTeams(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		userID := "usr-holdable-" + suffix
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "holdable")))
		team := func(name string) string {
			t.Helper()
			id := "team-holdable-" + name + "-" + suffix
			require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: id, Name: name}))
			return id
		}
		member := func(id string) {
			t.Helper()
			require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
				ProjectID: home, TeamID: id, UserID: userID, Status: domain.MembershipStatusActive,
			}))
		}

		admined, viewed, joined, gone := team("a-admined"), team("b-viewed"), team("c-joined"), team("d-gone")
		member(admined)
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewTeamAdminAssignment(home, admined, userID)))
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewTeamRoleAssignment(home, viewed, userID, domain.ProjectRoleViewer)))
		member(joined)
		member(gone)
		_, err := d.stmts.DeactivateTeam(t.Context(), home, gone)
		require.NoError(t, err)
		team("e-of-others")

		got, err := service.NewPlatformAccess(home).HoldableTeams(t.Context(), d.stmts, userID)
		require.NoError(t, err)
		assert.Equal(t, []domain.HoldableTeam{{ID: admined, Admin: true}, {ID: viewed}, {ID: joined}}, got)
	})
}
