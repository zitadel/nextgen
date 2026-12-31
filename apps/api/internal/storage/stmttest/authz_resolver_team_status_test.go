//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// TestAuthzResolver_TeamStatus pins ADR 053 §4 for teams: a team gives a user
// something only while it is active (#1240). DeactivateTeam deletes the team's
// membership edges and revokes the roles held on it, so each case writes them
// back after the deactivation: only the resolver's own read of the status can
// then refuse them.
func TestAuthzResolver_TeamStatus(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		persisted, err := d.stmts.LoadCatalogMutations(t.Context(), domain.SystemCatalogID)
		require.NoError(t, err)

		for _, tc := range []struct {
			name string
			// grant is what the team holds on the customer project.
			grant func(customer, team string) *domain.AuthzAssignment
			// join is what the user holds in the team.
			join func(t *testing.T, platform, team, user string) ([]*domain.AuthzMembershipEdge, []*domain.AuthzAssignment)
		}{
			{
				name: "a member of a granted team",
				grant: func(customer, team string) *domain.AuthzAssignment {
					return newTestAssignment(customer, "", domain.AuthzPrincipalTypeTeam, team, "project", "viewer", domain.NewProjectAssignmentScope())
				},
				join: func(t *testing.T, platform, team, user string) ([]*domain.AuthzMembershipEdge, []*domain.AuthzAssignment) {
					edge := domain.NewUserTeamMembershipEdge(platform, team, user)
					require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), edge))
					return []*domain.AuthzMembershipEdge{edge}, nil
				},
			},
			{
				name:  "a role on the owning team",
				grant: domain.NewClaimTeamAssignment,
				join: func(t *testing.T, platform, team, user string) ([]*domain.AuthzMembershipEdge, []*domain.AuthzAssignment) {
					role := domain.NewTeamRoleAssignment(platform, team, user, domain.ProjectRoleViewer)
					require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), role))
					return nil, []*domain.AuthzAssignment{role}
				},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				platform, platformSchema := ensureUserTestProject(t, d.stmts)
				customer, customerSchema := ensureUserTestProject(t, d.stmts)
				user := newPrincipalUser(t, d.stmts, platform, platformSchema, "user_ts_"+uniqueSuffix(t))
				target := newPrincipalUser(t, d.stmts, customer, customerSchema, "user_ts_target_"+uniqueSuffix(t))
				team := "team_ts_" + uniqueSuffix(t)
				require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(platform, team)))
				grant := tc.grant(customer, team)
				require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), grant))

				params := domain.AuthzCheckParams{
					CatalogID:              domain.SystemCatalogID,
					ProjectID:              customer,
					PrincipalHomeProjectID: platform,
					PrincipalType:          domain.AuthzPrincipalTypeUser,
					PrincipalID:            user,
					ObjectType:             "project",
					Relation:               "viewer",
				}
				g := resolver.GraphFromPersisted(persisted)
				g.ActiveUsers = map[resolver.UserKey]bool{{ProjectID: platform, UserID: user}: true}
				g.Resources = []*domain.ResourceScope{domain.NewUserResourceScope(customer, target)}

				// access requires every read path, and the oracle, to answer want.
				access := func(t *testing.T, want bool) {
					t.Helper()
					byID := params
					byID.ResourceID = target
					for _, p := range []domain.AuthzCheckParams{params, byID} {
						allowed, foothold, _, err := d.stmts.CheckAuthz(t.Context(), p)
						require.NoError(t, err)
						assert.Equal(t, want, allowed, "Check of %q allows", p.ResourceID)
						assert.Equal(t, want, foothold, "Check of %q foothold", p.ResourceID)
						assert.Equal(t, want, g.OracleCheckParams(p), "oracle Check of %q", p.ResourceID)
						assert.Equal(t, want, g.OracleFootholdParams(p), "oracle foothold of %q", p.ResourceID)
					}

					ok, err := d.stmts.HasAuthzProjectFoothold(t.Context(), customer, platform, domain.AuthzPrincipalTypeUser, user)
					require.NoError(t, err)
					assert.Equal(t, want, ok, "HasAuthzProjectFoothold")

					wantIDs := []string{}
					wantProjects := []string{}
					if want {
						wantIDs, wantProjects = []string{target}, []string{customer}
					}
					list := domain.AuthzListObjectsParams{AuthzCheckParams: params, ResourceKind: domain.ResourceKindUser}
					ids, err := d.stmts.ListAuthzObjectIDs(t.Context(), list)
					require.NoError(t, err)
					assert.ElementsMatch(t, wantIDs, ids, "ListAuthzObjectIDs")
					assert.ElementsMatch(t, wantIDs, g.OracleListParams(list), "oracle list")

					users, err := d.stmts.ListUsers(service.WithAuthzListFilter(t.Context(), list),
						&database.ListOptions[domain.UserField]{
							Filter: database.Equal(database.Col(domain.UserFieldProjectID), customer),
						}, service.UserQueryOptions{})
					require.NoError(t, err)
					assert.ElementsMatch(t, wantIDs, userIDs(users.Items), "list predicate")

					assert.ElementsMatch(t, wantProjects,
						listAuthorizedProjectIDs(t, d.stmts, authorizedUser{platform: platform, userID: user, teamID: team}),
						"ListAuthorizedProjects")
				}

				edges, roles := tc.join(t, platform, team, user)
				g.Memberships = edges
				g.Assignments = append([]*domain.AuthzAssignment{grant}, roles...)
				g.ActiveTeams = map[resolver.TeamKey]bool{{ProjectID: platform, TeamID: team}: true}
				access(t, true)

				changed, err := d.stmts.DeactivateTeam(t.Context(), platform, team)
				require.NoError(t, err)
				require.True(t, changed)
				edges, roles = tc.join(t, platform, team, user)
				g.Memberships = edges
				g.Assignments = append([]*domain.AuthzAssignment{grant}, roles...)
				g.ActiveTeams = nil
				access(t, false)
			})
		}

		// A team role is also a direct assignment of the user, which the team's
		// own by-id gate asks for in the team's project.
		t.Run("a team role on the team itself", func(t *testing.T) {
			project, schemaURL := ensureUserTestProject(t, d.stmts)
			user := newPrincipalUser(t, d.stmts, project, schemaURL, "user_ts_role_"+uniqueSuffix(t))
			team := "team_ts_role_" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(project, team)))
			g := resolver.GraphFromPersisted(persisted)
			g.ActiveUsers = map[resolver.UserKey]bool{{ProjectID: project, UserID: user}: true}
			params := domain.AuthzCheckParams{
				CatalogID: domain.SystemCatalogID, ProjectID: project,
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: user,
				ObjectType: domain.AuthzObjectTypeTeam, Relation: domain.ProjectRoleAdmin,
				ResourceID: team, ResourceTeamID: team,
			}
			access := func(t *testing.T, want bool) {
				t.Helper()
				allowed, foothold, _, err := d.stmts.CheckAuthz(t.Context(), params)
				require.NoError(t, err)
				assert.Equal(t, want, allowed, "Check allows")
				assert.Equal(t, want, foothold, "Check foothold")
				assert.Equal(t, want, g.OracleCheckParams(params), "oracle Check")
				assert.Equal(t, want, g.OracleFootholdParams(params), "oracle Check foothold")
				ok, err := d.stmts.HasAuthzProjectFoothold(t.Context(), project, "", domain.AuthzPrincipalTypeUser, user)
				require.NoError(t, err)
				assert.Equal(t, want, ok, "HasAuthzProjectFoothold")
				assert.Equal(t, want, g.OracleFoothold(project, "", domain.AuthzPrincipalTypeUser, user), "oracle foothold")
			}
			role := domain.NewTeamAdminAssignment(project, team, user)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), role))
			g.Assignments = []*domain.AuthzAssignment{role}
			g.ActiveTeams = map[resolver.TeamKey]bool{{ProjectID: project, TeamID: team}: true}
			access(t, true)
			_, err := d.stmts.DeactivateTeam(t.Context(), project, team)
			require.NoError(t, err)
			role = domain.NewTeamAdminAssignment(project, team, user)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), role))
			g.Assignments = []*domain.AuthzAssignment{role}
			g.ActiveTeams = nil
			access(t, false)
		})

		// The two footholds that read the protected project's own edges.
		t.Run("a local membership", func(t *testing.T) {
			project, schemaURL := ensureUserTestProject(t, d.stmts)
			user := newPrincipalUser(t, d.stmts, project, schemaURL, "user_ts_local_"+uniqueSuffix(t))
			team := "team_ts_local_" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(project, team)))
			footholds := func(t *testing.T, want bool) {
				t.Helper()
				params := domain.AuthzCheckParams{
					CatalogID: domain.SystemCatalogID, ProjectID: project,
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: user,
					ObjectType: "project", Relation: "viewer",
				}
				byID := params
				byID.ResourceID, byID.ResourceTeamID = team, team
				for _, p := range []domain.AuthzCheckParams{params, byID} {
					_, foothold, _, err := d.stmts.CheckAuthz(t.Context(), p)
					require.NoError(t, err)
					assert.Equal(t, want, foothold, "foothold of %q", p.ResourceID)
				}
			}
			edge := domain.NewUserTeamMembershipEdge(project, team, user)
			require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), edge))
			footholds(t, true)
			_, err := d.stmts.DeactivateTeam(t.Context(), project, team)
			require.NoError(t, err)
			require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), edge))
			footholds(t, false)
		})

		t.Run("project members", func(t *testing.T) {
			platform, schemaURL := ensureUserTestProject(t, d.stmts)
			customer := ensureProject(t, d.stmts)
			member := newPrincipalUser(t, d.stmts, platform, schemaURL, "user_ts_member_"+uniqueSuffix(t))
			owner := newPrincipalUser(t, d.stmts, platform, schemaURL, "user_ts_owner_"+uniqueSuffix(t))
			granted, owning := "team_ts_granted_"+uniqueSuffix(t), "team_ts_owning_"+uniqueSuffix(t)
			for _, team := range []string{granted, owning} {
				require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(platform, team)))
			}
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, owning)))
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
				newTestAssignment(customer, "", domain.AuthzPrincipalTypeTeam, granted, "project", "viewer", domain.NewProjectAssignmentScope())))
			join := func() {
				t.Helper()
				require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdge(platform, granted, member)))
				require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewTeamAdminAssignment(platform, owning, owner)))
			}
			members := func() []string {
				t.Helper()
				got, err := d.stmts.ListProjectMembers(t.Context(), customer, "", database.Page[domain.ProjectMemberField]{
					Limit: 100,
					OrderBy: database.OrderBy[domain.ProjectMemberField]{
						Columns: []database.Column[domain.ProjectMemberField]{database.Col(domain.ProjectMemberFieldUserID)},
					},
				})
				require.NoError(t, err)
				return memberUserIDs(got.Items)
			}

			join()
			assert.ElementsMatch(t, []string{member, owner}, members())
			for _, team := range []string{granted, owning} {
				_, err := d.stmts.DeactivateTeam(t.Context(), platform, team)
				require.NoError(t, err)
			}
			join()
			assert.Empty(t, members())
		})
	})
}
