//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// TestAuthzGrantSet pins GetAuthzGrantSet, what the platform tells a cell a
// platform user holds on a project (ADR 102 §3), and CheckAuthzGrants, the
// check that answers from it, on every path a grant reaches the project by.
func TestAuthzGrantSet(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		platform, schemaURL := ensureUserTestProject(t, d.stmts)
		customer := ensureProject(t, d.stmts)
		user := func(prefix string) string {
			t.Helper()
			return newPrincipalUser(t, d.stmts, platform, schemaURL, prefix+uniqueSuffix(t))
		}
		team := func(prefix string) string {
			t.Helper()
			id := prefix + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateTeam(ctx, newTestTeam(platform, id)))
			return id
		}
		assign := func(a *domain.AuthzAssignment) {
			t.Helper()
			require.NoError(t, d.stmts.CreateAuthzAssignment(ctx, a))
		}
		setOf := func(t *testing.T, userID string, platformProjectID string) *domain.AuthzGrantSet {
			t.Helper()
			set, err := d.stmts.GetAuthzGrantSet(ctx, domain.AuthzGrantSetParams{
				ProjectID:         customer,
				HomeProjectID:     platform,
				UserID:            userID,
				PlatformProjectID: platformProjectID,
			})
			require.NoError(t, err)
			require.Equal(t, customer, set.ProjectID)
			return set
		}
		type held struct {
			relation string
			path     domain.AuthzGrantPath
			scope    domain.AuthzScopeKind
			scopeID  string
		}
		heldOf := func(set *domain.AuthzGrantSet) []held {
			out := []held{}
			for _, g := range set.Grants {
				out = append(out, held{g.Relation, g.Path, g.ScopeKind, g.ScopeID})
			}
			return out
		}
		pathOf := func(t *testing.T, set *domain.AuthzGrantSet, userID, relation string) domain.AuthzGrantPath {
			t.Helper()
			path, err := d.stmts.CheckAuthzGrants(ctx, domain.AuthzCheckParams{
				CatalogID:     domain.SystemCatalogID,
				ProjectID:     customer,
				PrincipalType: domain.AuthzPrincipalTypeUser,
				PrincipalID:   userID,
				ObjectType:    "project",
				Relation:      relation,
				Grants:        set,
			})
			require.NoError(t, err)
			return path
		}

		t.Run("direct", func(t *testing.T) {
			u := user("user_gs_direct_")
			assign(newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u, "project", "editor", domain.NewProjectAssignmentScope()))
			set := setOf(t, u, "")
			assert.True(t, set.Active)
			assert.ElementsMatch(t, []held{{"editor", domain.AuthzGrantPathDirect, "", ""}}, heldOf(set))
			assert.Equal(t, domain.AuthzGrantPathDirect, pathOf(t, set, u, "viewer"))
			assert.Empty(t, pathOf(t, set, u, "admin"))
		})

		t.Run("team", func(t *testing.T) {
			u := user("user_gs_team_")
			tm := team("team_gs_team_")
			require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(ctx, domain.NewUserTeamMembershipEdge(platform, tm, u)))
			assign(newTestAssignment(customer, "", domain.AuthzPrincipalTypeTeam, tm, "project", "viewer", domain.NewProjectAssignmentScope()))
			set := setOf(t, u, "")
			assert.ElementsMatch(t, []held{{"viewer", domain.AuthzGrantPathTeam, "", ""}}, heldOf(set))
			assert.Equal(t, domain.AuthzGrantPathTeam, pathOf(t, set, u, "viewer"))
			assert.Empty(t, pathOf(t, set, u, "editor"))
		})

		t.Run("owning team", func(t *testing.T) {
			holder := team("team_gs_owner_")
			createOwningTeamGrant(t, d.stmts,
				newTestAssignment(customer, "", domain.AuthzPrincipalTypeTeam, holder, "project", "team", domain.NewProjectAssignmentScope()))

			admin := user("user_gs_owner_admin_")
			require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(ctx, domain.NewUserTeamMembershipEdge(platform, holder, admin)))
			assign(domain.NewTeamRoleAssignment(platform, holder, admin, "admin"))
			set := setOf(t, admin, "")
			assert.Contains(t, heldOf(set), held{"admin", domain.AuthzGrantPathOwningTeam, "", ""})
			assert.Equal(t, domain.AuthzGrantPathOwningTeam, pathOf(t, set, admin, "admin"))

			// A member of the holding team with no role on it holds the
			// tupleset alone: no role on the project, but a foothold (403).
			member := user("user_gs_owner_member_")
			require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(ctx, domain.NewUserTeamMembershipEdge(platform, holder, member)))
			set = setOf(t, member, "")
			assert.ElementsMatch(t, []held{{"team", domain.AuthzGrantPathTeam, "", ""}}, heldOf(set))
			assert.Empty(t, pathOf(t, set, member, "viewer"))
			assert.True(t, domain.HasFoothold(set.Live(time.Now())))
		})

		t.Run("platform admin path only from the platform project", func(t *testing.T) {
			u := user("user_gs_platform_")
			row := domain.NewPlatformAdminAssignment(platform, u)
			row.Relation = domain.ProjectRoleViewer
			assign(row)
			set := setOf(t, u, platform)
			assert.ElementsMatch(t, []held{{"viewer", domain.AuthzGrantPathPlatformAdmin, "", ""}}, heldOf(set))
			assert.Equal(t, domain.AuthzGrantPathPlatformAdmin, pathOf(t, set, u, "viewer"))
			assert.Empty(t, pathOf(t, set, u, "editor"))
			assert.False(t, domain.HasFoothold(set.Live(time.Now())), "the platform admin path is no foothold")

			assert.Empty(t, heldOf(setOf(t, u, "")), "no platform project, no platform admin path")
		})

		t.Run("a grant on the project wins over the platform admin path", func(t *testing.T) {
			u := user("user_gs_both_")
			assign(domain.NewPlatformAdminAssignment(platform, u))
			assign(newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u, "project", "viewer", domain.NewProjectAssignmentScope()))
			set := setOf(t, u, platform)
			assert.Equal(t, domain.AuthzGrantPathDirect, pathOf(t, set, u, "viewer"))
			assert.Equal(t, domain.AuthzGrantPathPlatformAdmin, pathOf(t, set, u, "admin"))
		})

		t.Run("scoped grants keep their scope", func(t *testing.T) {
			u := user("user_gs_scoped_")
			customerTeam := "team_gs_scoped_" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateTeam(ctx, newTestTeam(customer, customerTeam)))
			assign(newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u, "project", "viewer", domain.NewTeamAssignmentScope(customerTeam)))
			set := setOf(t, u, "")
			assert.ElementsMatch(t, []held{{"viewer", domain.AuthzGrantPathDirect, domain.AuthzScopeKindTeam, customerTeam}}, heldOf(set))
			assert.Empty(t, pathOf(t, set, u, "viewer"), "a team-scoped grant is no project-wide role")
		})

		t.Run("expiry", func(t *testing.T) {
			u := user("user_gs_expiry_")
			later := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
			lapsed := newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u, "project", "admin", domain.NewProjectAssignmentScope())
			past := time.Now().Add(-time.Hour)
			lapsed.ExpiresAt = &past
			assign(lapsed)
			live := newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u, "project", "viewer", domain.NewProjectAssignmentScope())
			live.ExpiresAt = &later
			assign(live)
			set := setOf(t, u, "")
			require.Len(t, set.Grants, 1, "a lapsed grant is not handed out")
			assert.Equal(t, "viewer", set.Grants[0].Relation)
			require.NotNil(t, set.Grants[0].ExpiresAt)
			assert.WithinDuration(t, later, *set.Grants[0].ExpiresAt, time.Second)
			set.Grants[0].ExpiresAt = &past
			assert.Empty(t, pathOf(t, set, u, "viewer"), "a grant past its expiry no longer answers")
		})

		t.Run("nothing held", func(t *testing.T) {
			u := user("user_gs_none_")
			set := setOf(t, u, platform)
			assert.True(t, set.Active)
			assert.Empty(t, set.Grants)
			assert.Empty(t, pathOf(t, set, u, "viewer"))
		})

		t.Run("an inactive user holds nothing", func(t *testing.T) {
			u := user("user_gs_inactive_")
			assign(newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u, "project", "admin", domain.NewProjectAssignmentScope()))
			require.NoError(t, d.stmts.DeactivateUser(ctx, platform, u))
			set := setOf(t, u, "")
			assert.False(t, set.Active)
			assert.Empty(t, set.Grants)
			assert.Empty(t, pathOf(t, set, u, "viewer"))

			missing := setOf(t, "user_gs_missing_"+uniqueSuffix(t), "")
			assert.False(t, missing.Active, "no user row in the home project")
		})

		t.Run("a grant set answers for its own project only", func(t *testing.T) {
			u := user("user_gs_other_")
			assign(newTestAssignment(customer, "", domain.AuthzPrincipalTypeUser, u, "project", "viewer", domain.NewProjectAssignmentScope()))
			set := setOf(t, u, "")
			path, err := d.stmts.CheckAuthzGrants(ctx, domain.AuthzCheckParams{
				CatalogID:     domain.SystemCatalogID,
				ProjectID:     ensureProject(t, d.stmts),
				PrincipalType: domain.AuthzPrincipalTypeUser,
				PrincipalID:   u,
				ObjectType:    "project",
				Relation:      "viewer",
				Grants:        set,
			})
			require.NoError(t, err)
			assert.Empty(t, path)
		})
	})
}
