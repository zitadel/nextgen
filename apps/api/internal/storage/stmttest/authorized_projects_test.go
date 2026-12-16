//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/authz/compiler"
	"github.com/zitadel/nextgen/internal/authz/openfga"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// authorizedProjectsOrderAsc is the discovery query's order when the caller
// asks for none; projectsOrderByCreationAsc is the one it can ask for.
var authorizedProjectsOrderAsc = database.OrderBy[domain.ProjectField]{
	Columns:   []database.Column[domain.ProjectField]{database.Col(domain.ProjectFieldID)},
	Direction: database.OrderAsc,
}

// authorizedUser is a user homed in a platform project, member and admin of
// one team there (ADR 099 §1: membership alone gives nothing).
type authorizedUser struct {
	platform, userID, teamID string
}

func seedAuthorizedUser(t *testing.T, stmts service.AllStatements) authorizedUser {
	t.Helper()
	u := authorizedUser{
		platform: ensureProject(t, stmts),
		userID:   "user_disc_" + uniqueSuffix(t),
		teamID:   "team_disc_" + uniqueSuffix(t),
	}
	require.NoError(t, stmts.CreateTeam(t.Context(), newTestTeam(u.platform, u.teamID)))
	require.NoError(t, stmts.UpsertAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdge(u.platform, u.teamID, u.userID)))
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), domain.NewTeamAdminAssignment(u.platform, u.teamID, u.userID)))
	return u
}

// ensureListedProject is ensureProject with the project's entry in the
// registry of projects, which listMyProjects reads (ADR 102 §2).
func ensureListedProject(t *testing.T, stmts service.AllStatements) string {
	t.Helper()
	return registerTestProject(t, stmts, ensureProject(t, stmts))
}

// ensureNamedListedProject is ensureListedProject with a name a search has
// to find.
func ensureNamedListedProject(t *testing.T, stmts service.AllStatements, name string) string {
	t.Helper()
	return registerTestProject(t, stmts, ensureNamedProject(t, stmts, name))
}

// registerTestProject puts the stored project's entry into the registry, with
// its name and timestamps, as the project service does on create.
func registerTestProject(t *testing.T, stmts service.AllStatements, projectID string) string {
	t.Helper()
	project, err := stmts.GetProjectByID(t.Context(), projectID)
	require.NoError(t, err)
	require.NoError(t, stmts.PutProjectRegistryEntry(t.Context(), &domain.ProjectRegistryEntry{
		ProjectID: project.ID, CellID: domain.DefaultCellID, Name: project.Name,
		Origins: []domain.Origin{}, CreatedAt: project.CreatedAt, UpdatedAt: project.UpdatedAt,
	}))
	t.Cleanup(func() { _, _ = stmts.DeleteProjectRegistryEntry(context.Background(), projectID) })
	return projectID
}

func registryProjectIDs(entries []*domain.ProjectRegistryEntry) []string {
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.ProjectID
	}
	return ids
}

func listAuthorizedProjectIDs(t *testing.T, stmts service.AllStatements, u authorizedUser) []string {
	t.Helper()
	return searchAuthorizedProjectIDs(t, stmts, u, nil)
}

// searchAuthorizedProjectIDs lists the user's projects that also match filter.
func searchAuthorizedProjectIDs(t *testing.T, stmts service.AllStatements, u authorizedUser, filter database.Filter[domain.ProjectField]) []string {
	t.Helper()
	result, err := stmts.ListMyProjects(t.Context(), u.platform, u.userID, &database.ListOptions[domain.ProjectField]{
		Filter:     filter,
		Pagination: database.Page[domain.ProjectField]{Limit: 100, OrderBy: authorizedProjectsOrderAsc},
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	return registryProjectIDs(result.Items)
}

func TestListMyProjects(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("owning team grant", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			customer := ensureListedProject(t, d.stmts)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, u.teamID)))
			assert.Equal(t, []string{customer}, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		// ADR 102 §2: the list reads the platform's registry, never a
		// cell's projects table, so a project without an entry is not listed.
		t.Run("a project the registry does not hold is not listed", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			unregistered := ensureProject(t, d.stmts)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(unregistered, u.teamID)))
			assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		t.Run("plain member of the owning team lists nothing", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			plain := "user_disc_plain_" + uniqueSuffix(t)
			require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdge(u.platform, u.teamID, plain)))
			customer := ensureListedProject(t, d.stmts)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, u.teamID)))
			require.Equal(t, []string{customer}, listAuthorizedProjectIDs(t, d.stmts, u), "the team's admin lists it")
			assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, authorizedUser{platform: u.platform, userID: plain, teamID: u.teamID}))
		})

		t.Run("direct user grant", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			customer := ensureListedProject(t, d.stmts)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
				newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u.userID, "project", "viewer", domain.NewProjectAssignmentScope())))
			assert.Equal(t, []string{customer}, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		t.Run("direct and team grant on the same project yield one row", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			customer := ensureListedProject(t, d.stmts)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, u.teamID)))
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
				newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u.userID, "project", "viewer", domain.NewProjectAssignmentScope())))
			assert.Equal(t, []string{customer}, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		t.Run("no grants", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			ensureListedProject(t, d.stmts)
			assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		t.Run("revoked grant", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			customer := ensureListedProject(t, d.stmts)
			a := domain.NewClaimTeamAssignment(customer, u.teamID)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), a))
			require.NoError(t, d.stmts.RevokeAuthzAssignment(t.Context(), customer, a.ID))
			assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		t.Run("expired grant", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			customer := ensureListedProject(t, d.stmts)
			expired := time.Now().Add(-time.Hour)
			a := newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u.userID, "project", "viewer", domain.NewProjectAssignmentScope())
			a.ExpiresAt = &expired
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), a))
			assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		t.Run("deactivated team drops the edge", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			customer := ensureListedProject(t, d.stmts)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, u.teamID)))
			require.Equal(t, []string{customer}, listAuthorizedProjectIDs(t, d.stmts, u))
			changed, err := d.stmts.DeactivateTeam(t.Context(), u.platform, u.teamID)
			require.NoError(t, err)
			require.True(t, changed)
			assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		t.Run("team scoped grant is not project level", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			customer := ensureListedProject(t, d.stmts)
			scopeTeam := "team_scope_" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(customer, scopeTeam)))
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
				newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u.userID, "project", "viewer", domain.NewTeamAssignmentScope(scopeTeam))))
			assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		// The edge sits in the project being listed, which is the one place a
		// lookup keyed to the wrong project would find it. The user's home
		// project holds no edge for this team, so the list must stay empty.
		t.Run("edge in the listed project does not carry the grant", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			customer := ensureListedProject(t, d.stmts)
			customerTeam := "team_customer_" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(customer, customerTeam)))
			require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdge(customer, customerTeam, u.userID)))
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, customerTeam)))
			assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		// CheckAuthz only ever evaluates the active system catalog, so a grant
		// on any other catalog must not make a project discoverable.
		t.Run("app-group catalog assignment is ignored", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			customer := ensureListedProject(t, d.stmts)

			model, err := openfga.ParseDSL(sampleCatalogOpenFGAModel)
			require.NoError(t, err)
			output, err := compiler.Compile(model)
			require.NoError(t, err)
			appCatalogID := "cat_app_" + uniqueSuffix(t)
			require.NoError(t, d.stmts.PersistCatalogVersion(t.Context(), domain.AuthzCatalogVersion{
				ID: appCatalogID, CatalogKind: domain.AuthzCatalogKindAppGroup, OwnerID: "owner_" + uniqueSuffix(t), Version: 1,
			}, output.Catalog))

			appGrant := &domain.AuthzAssignment{
				ProjectID: customer, CatalogID: appCatalogID,
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: u.userID,
				ObjectType: "project", Relation: "viewer",
			}
			appGrant.ApplyScope(domain.NewProjectAssignmentScope())
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), appGrant))

			assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
		})

		// The third arm of ADR 053 §6: nothing joins the user to the owning team,
		// so only the tuple-to-userset path authorizes these. The fixtures mirror
		// the resolver's "check ttu general …" cases one for one.
		t.Run("tuple to userset", func(t *testing.T) {
			// seedTTU gives the project an owning-team grant held by a fresh team
			// and returns both ids. The user gets no edge into that team.
			seedTTU := func(t *testing.T, u authorizedUser) (customer, team string) {
				t.Helper()
				customer = ensureListedProject(t, d.stmts)
				team = "team_ttu_" + uniqueSuffix(t)
				require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(customer, team)))
				require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
					newTestAssignment(customer, "", domain.AuthzPrincipalTypeTeam, team, "project", "team", domain.NewProjectAssignmentScope())))
				return customer, team
			}

			t.Run("user held team role with team scope", func(t *testing.T) {
				u := seedAuthorizedUser(t, d.stmts)
				customer, team := seedTTU(t, u)
				require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
					newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u.userID, "team", "viewer", domain.NewTeamAssignmentScope(team))))
				assert.Equal(t, []string{customer}, listAuthorizedProjectIDs(t, d.stmts, u))
			})

			// Team roles at resource or project scope, or held by a team, are
			// refused on write (ValidateAssignment), so they have no case here.

			t.Run("wrong team scope is absent", func(t *testing.T) {
				u := seedAuthorizedUser(t, d.stmts)
				customer, _ := seedTTU(t, u)
				other := "team_ttu_other_" + uniqueSuffix(t)
				require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(customer, other)))
				require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
					newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u.userID, "team", "viewer", domain.NewTeamAssignmentScope(other))))
				assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
			})

			t.Run("revoked team role row is absent", func(t *testing.T) {
				u := seedAuthorizedUser(t, d.stmts)
				customer, team := seedTTU(t, u)
				a := newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u.userID, "team", "viewer", domain.NewTeamAssignmentScope(team))
				require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), a))
				require.Equal(t, []string{customer}, listAuthorizedProjectIDs(t, d.stmts, u))

				require.NoError(t, d.stmts.RevokeAuthzAssignment(t.Context(), customer, a.ID))
				assert.Empty(t, listAuthorizedProjectIDs(t, d.stmts, u))
			})
		})

		t.Run("paging", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			want := make([]string, 0, 3)
			for range 3 {
				customer := ensureListedProject(t, d.stmts)
				require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(customer, u.teamID)))
				want = append(want, customer)
			}
			slices.Sort(want)

			first, err := d.stmts.ListMyProjects(t.Context(), u.platform, u.userID, &database.ListOptions[domain.ProjectField]{
				Pagination: database.Page[domain.ProjectField]{Limit: 2, OrderBy: authorizedProjectsOrderAsc},
			})
			require.NoError(t, err)
			assert.Equal(t, want[:2], registryProjectIDs(first.Items))
			require.NotEmpty(t, first.NextCursor)

			second, err := d.stmts.ListMyProjects(t.Context(), u.platform, u.userID, &database.ListOptions[domain.ProjectField]{
				Pagination: database.Page[domain.ProjectField]{Limit: 2, OrderBy: authorizedProjectsOrderAsc, Cursor: first.NextCursor},
			})
			require.NoError(t, err)
			assert.Equal(t, want[2:], registryProjectIDs(second.Items))
			assert.Empty(t, second.NextCursor)

			_, err = d.stmts.ListMyProjects(t.Context(), u.platform, u.userID, &database.ListOptions[domain.ProjectField]{
				Pagination: database.Page[domain.ProjectField]{
					Limit: 2,
					OrderBy: database.OrderBy[domain.ProjectField]{
						Columns:   []database.Column[domain.ProjectField]{database.Col(domain.ProjectFieldName)},
						Direction: database.OrderAsc,
					},
					Cursor: first.NextCursor,
				},
			})
			assertDatabaseErrorCode(t, err, "db.cursor_order_mismatch")
		})

		// ADR 053 §6: search composes with the authorization predicate in the
		// same statement. A match the user cannot act on stays out, as does a
		// reachable project whose name does not match, and the match ignores
		// case on whichever arm reaches the project.
		t.Run("name search", func(t *testing.T) {
			u := seedAuthorizedUser(t, d.stmts)
			needle := strings.ToLower(rand.Text())
			viaTeam := ensureNamedListedProject(t, d.stmts, "Acme "+strings.ToUpper(needle))
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(viaTeam, u.teamID)))
			direct := ensureNamedListedProject(t, d.stmts, "the "+needle+" shop")
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
				newTestAssignment(direct, "", domain.AuthzPrincipalTypeUser, u.userID, "project", "viewer", domain.NewProjectAssignmentScope())))
			other := ensureNamedListedProject(t, d.stmts, "Other")
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(other, u.teamID)))
			ensureNamedListedProject(t, d.stmts, "Unreachable "+needle)

			want := []string{viaTeam, direct}
			slices.Sort(want)
			assert.Equal(t, want, searchAuthorizedProjectIDs(t, d.stmts, u,
				database.StringContainsFold(database.Col(domain.ProjectFieldName), needle)))
		})
	})
}
