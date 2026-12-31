package resolver

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/authz/compiler"
	"github.com/zitadel/nextgen/internal/domain"
)

// activeIn marks users active in their home project. A user principal missing
// from Graph.ActiveUsers holds nothing (ADR 053 §4).
func activeIn(home string, users ...string) map[UserKey]bool {
	m := make(map[UserKey]bool, len(users))
	for _, u := range users {
		m[UserKey{ProjectID: home, UserID: u}] = true
	}
	return m
}

// activeTeams marks teams active in their home project. A membership or a role
// on a team missing from Graph.ActiveTeams gives nothing (ADR 053 §4).
func activeTeams(home string, teams ...string) map[TeamKey]bool {
	m := make(map[TeamKey]bool, len(teams))
	for _, team := range teams {
		m[TeamKey{ProjectID: home, TeamID: team}] = true
	}
	return m
}

func TestOracle_HandBuilt(t *testing.T) {
	closure := []compiler.Implication{
		{Source: compiler.Relation{Type: "project", Name: "viewer"}, Implied: compiler.Relation{Type: "project", Name: "viewer"}, Depth: 0},
		{Source: compiler.Relation{Type: "project", Name: "viewer"}, Implied: compiler.Relation{Type: "project", Name: "editor"}, Depth: 1},
		{Source: compiler.Relation{Type: "project", Name: "editor"}, Implied: compiler.Relation{Type: "project", Name: "editor"}, Depth: 0},
		{Source: compiler.Relation{Type: "team", Name: "member"}, Implied: compiler.Relation{Type: "team", Name: "member"}, Depth: 0},
	}
	edges := []compiler.ExpressionEdge{
		{
			Target:   compiler.Relation{Type: "project", Name: "viewer"},
			Kind:     compiler.TermTupleToUserset,
			Source:   compiler.Relation{Type: "team", Name: "member"},
			Tupleset: compiler.Relation{Type: "project", Name: "team"},
			Position: 1,
		},
	}

	t.Run("direct allow", func(t *testing.T) {
		g := Graph{
			ActiveUsers: activeIn("p1", "alice", "bob"),
			Closure:     closure,
			Assignments: []*domain.AuthzAssignment{{
				ProjectID: "p1", CatalogID: "c1",
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "alice",
				ObjectType: "project", Relation: "viewer",
				ScopeKind: domain.AuthzScopeKindProject,
			}},
		}
		assert.True(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "alice", "project", "viewer"))
		assert.True(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "alice", "project", "editor"))
		assert.False(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "bob", "project", "viewer"))
	})

	t.Run("team expand", func(t *testing.T) {
		g := Graph{
			ActiveUsers: activeIn("p1", "alice"),
			Closure:     closure,
			Assignments: []*domain.AuthzAssignment{{
				ProjectID: "p1", CatalogID: "c1",
				PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: "eng",
				ObjectType: "project", Relation: "viewer",
				ScopeKind: domain.AuthzScopeKindProject,
			}},
			ActiveTeams: activeTeams("p1", "eng"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("p1", "eng", "alice"),
			},
		}
		assert.True(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "alice", "project", "viewer"))
		assert.False(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "bob", "project", "viewer"))
	})

	t.Run("ttu", func(t *testing.T) {
		g := Graph{
			ActiveUsers: activeIn("p1", "alice"),
			Closure:     closure,
			Edges:       edges,
			Assignments: []*domain.AuthzAssignment{{
				ProjectID: "p1", CatalogID: "c1",
				PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: "eng",
				ObjectType: "project", Relation: "team",
				ScopeKind: domain.AuthzScopeKindProject,
			}},
			ActiveTeams: activeTeams("p1", "eng"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("p1", "eng", "alice"),
			},
		}
		assert.True(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "alice", "project", "viewer"))
		assert.False(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "bob", "project", "viewer"))
	})

	t.Run("ttu malformed tupleset principal type", func(t *testing.T) {
		scoped := &domain.AuthzAssignment{
			ProjectID: "p1", CatalogID: "c1",
			PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "alice",
			ObjectType: "team", Relation: "member",
		}
		scoped.ApplyScope(domain.NewResourceAssignmentScope("alice"))
		g := Graph{
			ActiveUsers: activeIn("p1", "alice"),
			Closure:     closure,
			Edges:       edges,
			Assignments: []*domain.AuthzAssignment{
				{
					ProjectID: "p1", CatalogID: "c1",
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "alice",
					ObjectType: "project", Relation: "team",
					ScopeKind: domain.AuthzScopeKindProject,
				},
				scoped,
			},
		}
		assert.False(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "alice", "project", "viewer"))
	})

	t.Run("revoked and expired", func(t *testing.T) {
		revoked := time.Now()
		past := time.Now().Add(-time.Hour)
		g := Graph{
			ActiveUsers: activeIn("p1", "alice", "bob"),
			Closure:     closure,
			Assignments: []*domain.AuthzAssignment{
				{
					ProjectID: "p1", CatalogID: "c1",
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "alice",
					ObjectType: "project", Relation: "viewer",
					ScopeKind: domain.AuthzScopeKindProject,
					RevokedAt: &revoked,
				},
				{
					ProjectID: "p1", CatalogID: "c1",
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "bob",
					ObjectType: "project", Relation: "viewer",
					ScopeKind: domain.AuthzScopeKindProject,
					ExpiresAt: &past,
				},
			},
		}
		assert.False(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "alice", "project", "viewer"))
		assert.False(t, g.OracleCheck("p1", "p1", domain.AuthzPrincipalTypeUser, "bob", "project", "viewer"))
	})

	t.Run("foothold membership only", func(t *testing.T) {
		g := Graph{
			ActiveUsers: activeIn("p1", "alice"),
			ActiveTeams: activeTeams("p1", "eng"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("p1", "eng", "alice"),
			},
		}
		assert.True(t, g.OracleFoothold("p1", "", domain.AuthzPrincipalTypeUser, "alice"))
		assert.False(t, g.OracleFoothold("p1", "", domain.AuthzPrincipalTypeUser, "bob"))
	})

	t.Run("foreign team foothold uses home", func(t *testing.T) {
		g := Graph{
			ActiveUsers: activeIn("platform", "alice"),
			Closure:     closure,
			Assignments: []*domain.AuthzAssignment{{
				ProjectID: "customer", CatalogID: "c1",
				PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: "agency",
				ObjectType: "project", Relation: "viewer",
				ScopeKind: domain.AuthzScopeKindProject,
			}},
			ActiveTeams: activeTeams("platform", "agency"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("platform", "agency", "alice"),
			},
		}
		assert.True(t, g.OracleCheck("customer", "platform", domain.AuthzPrincipalTypeUser, "alice", "project", "viewer"))
		assert.False(t, g.OracleCheck("customer", "platform", domain.AuthzPrincipalTypeUser, "alice", "team", "member"))
		assert.True(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "alice"))
		assert.False(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "bob"))
		assert.False(t, g.OracleFoothold("customer", "", domain.AuthzPrincipalTypeUser, "alice"))
		assert.False(t, g.OracleFoothold("customer", "customer", domain.AuthzPrincipalTypeUser, "alice"))
		assert.False(t, g.OracleCheck("customer", "", domain.AuthzPrincipalTypeUser, "alice", "project", "viewer"))

		g.Resources = []*domain.ResourceScope{domain.NewUserResourceScope("customer", "usr_1")}
		assert.Equal(t, []string{"usr_1"}, g.OracleList("customer", "platform", domain.AuthzPrincipalTypeUser, "alice", domain.ResourceKindUser, "project", "viewer"))
		assert.Empty(t, g.OracleList("customer", "", domain.AuthzPrincipalTypeUser, "alice", domain.ResourceKindUser, "project", "viewer"))

		noGrant := Graph{
			ActiveTeams: activeTeams("platform", "agency"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("platform", "agency", "alice"),
			},
		}
		assert.False(t, noGrant.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "alice"))
	})

	t.Run("targeted foothold follows scope", func(t *testing.T) {
		teamA, resX := "team_a", "usr_x"
		g := Graph{
			ActiveUsers: activeIn("p1", "scoped", "single", "wide", "member", "nobody"),
			Assignments: []*domain.AuthzAssignment{
				{ProjectID: "p1", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "scoped",
					ScopeKind: domain.AuthzScopeKindTeam, ScopeTeamID: &teamA},
				{ProjectID: "p1", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "single",
					ScopeKind: domain.AuthzScopeKindResource, ScopeResourceID: &resX},
				{ProjectID: "p1", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "wide",
					ScopeKind: domain.AuthzScopeKindProject},
			},
			ActiveTeams: activeTeams("p1", "team_m"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("p1", "team_m", "member"),
			},
		}
		at := func(principal, resourceID, resourceTeamID string) bool {
			return g.OracleFootholdParams(domain.AuthzCheckParams{
				ProjectID: "p1", PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: principal,
				ResourceID: resourceID, ResourceTeamID: resourceTeamID,
			})
		}
		assert.True(t, at("scoped", "team_a", "team_a"))
		assert.False(t, at("scoped", "team_b", "team_b"))
		assert.False(t, at("scoped", "usr_y", ""))
		assert.True(t, at("scoped", "", ""), "no target: project-wide")

		assert.True(t, at("single", "usr_x", ""))
		assert.False(t, at("single", "usr_y", ""))

		assert.True(t, at("wide", "team_b", "team_b"))

		assert.True(t, at("member", "team_m", "team_m"))
		assert.False(t, at("member", "team_b", "team_b"))
		assert.True(t, at("member", "", ""))

		assert.True(t, at("nobody", "nobody", ""), "own user record")
		assert.False(t, at("nobody", "usr_y", ""))
	})

	t.Run("local membership shortcut ignores distinct home", func(t *testing.T) {
		g := Graph{
			ActiveUsers: activeIn("platform", "alice"),
			ActiveTeams: activeTeams("customer", "local"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("customer", "local", "alice"),
			},
		}
		assert.True(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "alice"))
		assert.False(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "bob"))
	})

	// ADR 053 §4: every path a user principal takes holds only while the user is
	// active in their home project, the direct grant included (#1234).
	t.Run("an inactive user holds nothing", func(t *testing.T) {
		g := Graph{
			Closure: closure,
			Edges:   edges,
			Assignments: []*domain.AuthzAssignment{
				{
					ProjectID: "customer", CatalogID: "c1",
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "alice",
					ObjectType: "project", Relation: "viewer",
					ScopeKind: domain.AuthzScopeKindProject,
				},
				{
					ProjectID: "customer", CatalogID: "c1",
					PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: "agency",
					ObjectType: "project", Relation: "team",
					ScopeKind: domain.AuthzScopeKindProject,
				},
			},
			ActiveTeams: activeTeams("platform", "agency"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("platform", "agency", "bob"),
			},
			Resources: []*domain.ResourceScope{domain.NewUserResourceScope("customer", "usr_1")},
		}
		decide := func(user string) []bool {
			by := domain.AuthzCheckParams{
				ProjectID: "customer", PrincipalHomeProjectID: "platform",
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: user,
				ObjectType: "project", Relation: "viewer", ResourceID: user,
			}
			return []bool{
				g.OracleCheck("customer", "platform", domain.AuthzPrincipalTypeUser, user, "project", "viewer"),
				g.OracleCheckParams(by),
				g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, user),
				g.OracleFootholdParams(by),
				len(g.OracleList("customer", "platform", domain.AuthzPrincipalTypeUser, user, domain.ResourceKindUser, "project", "viewer")) > 0,
			}
		}
		all := []bool{true, true, true, true, true}
		none := []bool{false, false, false, false, false}

		g.ActiveUsers = activeIn("platform", "alice", "bob")
		assert.Equal(t, all, decide("alice"), "direct grant")
		assert.Equal(t, all, decide("bob"), "tuple-to-userset through a team")

		g.ActiveUsers = activeIn("customer", "alice", "bob")
		assert.Equal(t, none, decide("alice"), "active in the target, not the home project")

		g.ActiveUsers = nil
		assert.Equal(t, none, decide("alice"), "direct grant")
		assert.Equal(t, none, decide("bob"), "tuple-to-userset through a team")
	})

	// ADR 053 §4: a team gives a user something only while it is active, through
	// a membership and through a role on it alike (#1240).
	t.Run("an inactive team gives nothing", func(t *testing.T) {
		g := Graph{
			ActiveUsers: activeIn("platform", "member", "admin"),
			Closure: append([]compiler.Implication{
				{Source: compiler.Relation{Type: "team", Name: "admin"}, Implied: compiler.Relation{Type: "team", Name: "member"}, Depth: 1},
			}, closure...),
			Edges: edges,
			Assignments: []*domain.AuthzAssignment{
				{
					ProjectID: "customer", CatalogID: "c1",
					PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: "agency",
					ObjectType: "project", Relation: "team",
					ScopeKind: domain.AuthzScopeKindProject,
				},
				domain.NewTeamRoleAssignment("platform", "agency", "admin", "admin"),
			},
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("platform", "agency", "member"),
			},
		}
		for _, user := range []string{"member", "admin"} {
			g.ActiveTeams = activeTeams("platform", "agency")
			assert.True(t, g.OracleCheck("customer", "platform", domain.AuthzPrincipalTypeUser, user, "project", "viewer"), user)
			assert.True(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, user), user)

			g.ActiveTeams = activeTeams("customer", "agency")
			assert.False(t, g.OracleCheck("customer", "platform", domain.AuthzPrincipalTypeUser, user, "project", "viewer"), "%s: active in the target, not the home project", user)

			g.ActiveTeams = nil
			assert.False(t, g.OracleCheck("customer", "platform", domain.AuthzPrincipalTypeUser, user, "project", "viewer"), user)
			assert.False(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, user), user)
		}
	})

	t.Run("sk_team constraint", func(t *testing.T) {
		g := Graph{
			Closure: closure,
			Assignments: []*domain.AuthzAssignment{{
				ProjectID: "p1", CatalogID: "c1",
				PrincipalType: domain.AuthzPrincipalTypeSKTeam, PrincipalID: "sk",
				ObjectType: "project", Relation: "viewer",
				ScopeKind: domain.AuthzScopeKindProject,
			}},
			ActiveTeams: activeTeams("p1", "eng"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("p1", "eng", "alice"),
			},
			Resources: []*domain.ResourceScope{
				domain.NewUserResourceScope("p1", "alice"),
				domain.NewUserResourceScope("p1", "bob"),
			},
		}
		in := domain.AuthzCheckParams{
			ProjectID: "p1", PrincipalType: domain.AuthzPrincipalTypeSKTeam, PrincipalID: "sk",
			ObjectType: "project", Relation: "viewer",
			ConstraintTeamID: "eng", ResourceID: "alice",
		}
		out := in
		out.ResourceID = "bob"
		assert.True(t, g.OracleCheckParams(in))
		assert.False(t, g.OracleCheckParams(out))
		assert.Equal(t, []string{"alice"}, g.OracleListParams(domain.AuthzListObjectsParams{
			AuthzCheckParams: in,
			ResourceKind:     domain.ResourceKindUser,
		}))
	})

	t.Run("sk_team constraint non-user rsi", func(t *testing.T) {
		eng := "eng"
		other := "other"
		g := Graph{
			Closure: closure,
			Assignments: []*domain.AuthzAssignment{{
				ProjectID: "p1", CatalogID: "c1",
				PrincipalType: domain.AuthzPrincipalTypeSKTeam, PrincipalID: "sk",
				ObjectType: "project", Relation: "viewer",
				ScopeKind: domain.AuthzScopeKindProject,
			}},
			Resources: []*domain.ResourceScope{
				{ResourceID: "brand_in", ResourceKind: domain.ResourceKindBranding, ProjectID: "p1", TeamID: &eng},
				{ResourceID: "brand_out", ResourceKind: domain.ResourceKindBranding, ProjectID: "p1", TeamID: &other},
				{ResourceID: eng, ResourceKind: domain.ResourceKindBranding, ProjectID: "p1", TeamID: &other},
			},
		}
		in := domain.AuthzCheckParams{
			ProjectID: "p1", PrincipalType: domain.AuthzPrincipalTypeSKTeam, PrincipalID: "sk",
			ObjectType: "project", Relation: "viewer",
			ConstraintTeamID: eng, ResourceID: "brand_in", ResourceTeamID: eng,
		}
		out := in
		out.ResourceID = "brand_out"
		out.ResourceTeamID = other
		assert.True(t, g.OracleCheckParams(in))
		assert.False(t, g.OracleCheckParams(out))
		assert.Equal(t, []string{"brand_in"}, g.OracleListParams(domain.AuthzListObjectsParams{
			AuthzCheckParams: in,
			ResourceKind:     domain.ResourceKindBranding,
		}))
	})
}

func TestOracle_FootholdPrincipalMatch(t *testing.T) {
	t.Parallel()
	closure := []compiler.Implication{
		{Source: compiler.Relation{Type: "project", Name: "viewer"}, Implied: compiler.Relation{Type: "project", Name: "viewer"}, Depth: 0},
	}

	t.Run("direct user assignment ignores distinct home", func(t *testing.T) {
		g := Graph{
			ActiveUsers: activeIn("platform", "alice"),
			Closure:     closure,
			Assignments: []*domain.AuthzAssignment{{
				ProjectID: "customer", CatalogID: "c1",
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "alice",
				ObjectType: "project", Relation: "viewer",
				ScopeKind: domain.AuthzScopeKindProject,
			}},
		}
		assert.True(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "alice"))
		assert.True(t, g.OracleCheck("customer", "platform", domain.AuthzPrincipalTypeUser, "alice", "project", "viewer"))
		assert.False(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "bob"))
	})

	t.Run("team principal assignment ignores distinct home", func(t *testing.T) {
		g := Graph{
			Closure: closure,
			Assignments: []*domain.AuthzAssignment{{
				ProjectID: "customer", CatalogID: "c1",
				PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: "agency",
				ObjectType: "project", Relation: "viewer",
				ScopeKind: domain.AuthzScopeKindProject,
			}},
		}
		assert.True(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeTeam, "agency"))
		assert.True(t, g.OracleCheck("customer", "platform", domain.AuthzPrincipalTypeTeam, "agency", "project", "viewer"))
		assert.False(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "agency"))
	})

	t.Run("revoked foreign team assignment is not foothold", func(t *testing.T) {
		revoked := time.Now()
		g := Graph{
			ActiveUsers: activeIn("platform", "alice"),
			Assignments: []*domain.AuthzAssignment{{
				ProjectID: "customer", CatalogID: "c1",
				PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: "agency",
				ObjectType: "project", Relation: "viewer",
				ScopeKind: domain.AuthzScopeKindProject,
				RevokedAt: &revoked,
			}},
			ActiveTeams: activeTeams("platform", "agency"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("platform", "agency", "alice"),
			},
		}
		assert.False(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "alice"))
		assert.False(t, g.OracleCheck("customer", "platform", domain.AuthzPrincipalTypeUser, "alice", "project", "viewer"))
	})

	t.Run("non-user principal skips local membership shortcut", func(t *testing.T) {
		g := Graph{
			ActiveUsers: activeIn("platform", "agency"),
			ActiveTeams: activeTeams("customer", "local"),
			Memberships: []*domain.AuthzMembershipEdge{
				domain.NewUserTeamMembershipEdge("customer", "local", "agency"),
			},
		}
		assert.True(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeUser, "agency"))
		assert.False(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeTeam, "agency"))
		assert.False(t, g.OracleFoothold("customer", "platform", domain.AuthzPrincipalTypeSKProj, "agency"))
	})
}
