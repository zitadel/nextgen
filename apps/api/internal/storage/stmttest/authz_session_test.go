//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
)

// TestAuthzCheckSessionUser pins the implied session.user tuple (ADR 094 §2):
// the session's own user, active in the session's project, and nobody else.
func TestAuthzCheckSessionUser(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		alice := newPrincipalUser(t, d.stmts, projectID, schemaURL, "user_su_alice_"+uniqueSuffix(t))
		bob := newPrincipalUser(t, d.stmts, projectID, schemaURL, "user_su_bob_"+uniqueSuffix(t))
		mine := createUserBoundSession(t, d.stmts, projectID, alice)
		anonymous := createAnonymousSession(t, d.stmts, projectID)

		ask := func(projectID, sessionID, userID string) bool {
			t.Helper()
			ok, err := d.stmts.CheckSessionUser(ctx, domain.AuthzSessionUserParams{ProjectID: projectID, SessionID: sessionID, UserID: userID})
			require.NoError(t, err)
			return ok
		}

		assert.True(t, ask(projectID, mine.ID, alice), "the session's own user")
		assert.False(t, ask(projectID, mine.ID, bob), "another user of the project")
		assert.False(t, ask(projectID, anonymous.ID, alice), "a session nobody signed in to")
		assert.False(t, ask(projectID, "sess_missing_"+uniqueSuffix(t), alice), "no such session")
		assert.False(t, ask(ensureProject(t, d.stmts), mine.ID, alice), "the session in another project")

		require.NoError(t, d.stmts.DeactivateUser(ctx, projectID, alice))
		assert.False(t, ask(projectID, mine.ID, alice), "a deactivated user holds nothing")
	})
}

// TestAuthzSessionAssignmentsAreRefused holds escalation path 7 of ADR 094 in
// every dialect: no assignment names a session.
func TestAuthzSessionAssignmentsAreRefused(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		mallory := newPrincipalUser(t, d.stmts, projectID, schemaURL, "user_su_mallory_"+uniqueSuffix(t))
		a := newTestAssignment(projectID, "", domain.AuthzPrincipalTypeUser, mallory,
			domain.AuthzObjectTypeSession, domain.AuthzRelationSessionReader, domain.NewResourceAssignmentScope("sess_someone"))
		assert.ErrorIs(t, d.stmts.CreateAuthzAssignment(t.Context(), a), authz.ErrImpliedAssignment)
	})
}

// TestAuthzResolver_SessionOracleAgreement asks the resolver, over each
// dialect's statements, every session relation for a session's user, another
// user, a project admin, an owning team's member, an editor, a viewer, a
// platform admin, the project secret and a stranger, and holds each answer
// and its foothold to the oracle.
func TestAuthzResolver_SessionOracleAgreement(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		ctx := t.Context()
		persisted, err := d.stmts.LoadCatalogMutations(ctx, domain.SystemCatalogID)
		require.NoError(t, err)

		// A project of the test's own stands in for the platform project.
		platform, platformSchema := ensureUserTestProject(t, d.stmts)
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		user := func(project, schema, name string) string {
			return newPrincipalUser(t, d.stmts, project, schema, "user_so_"+name+"_"+suffix)
		}
		alice, bob := user(projectID, schemaURL, "alice"), user(projectID, schemaURL, "bob")
		admin, editor := user(projectID, schemaURL, "admin"), user(projectID, schemaURL, "editor")
		viewer, stranger := user(projectID, schemaURL, "viewer"), user(projectID, schemaURL, "stranger")
		operator, owner := user(platform, platformSchema, "op"), user(platform, platformSchema, "owner")
		ownerTeam := "team_so_owners_" + suffix
		require.NoError(t, d.stmts.CreateTeam(ctx, newTestTeam(platform, ownerTeam)))
		ownerEdge := domain.NewUserTeamMembershipEdge(platform, ownerTeam, owner)
		require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(ctx, ownerEdge))

		var assignments []*domain.AuthzAssignment
		grant := func(a *domain.AuthzAssignment) {
			t.Helper()
			require.NoError(t, d.stmts.CreateAuthzAssignment(ctx, a))
			assignments = append(assignments, a)
		}
		project := domain.NewProjectAssignmentScope()
		grant(newTestAssignment(projectID, "", domain.AuthzPrincipalTypeUser, admin, "project", "admin", project))
		grant(newTestAssignment(projectID, "", domain.AuthzPrincipalTypeUser, editor, "project", "editor", project))
		grant(newTestAssignment(projectID, "", domain.AuthzPrincipalTypeUser, viewer, "project", "viewer", project))
		grant(newTestAssignment(projectID, "", domain.AuthzPrincipalTypeSKProj, projectID, "project", "admin", project))
		owning := newTestAssignment(projectID, "", domain.AuthzPrincipalTypeTeam, ownerTeam, "project", "team", project)
		createOwningTeamGrant(t, d.stmts, owning)
		assignments = append(assignments, owning)
		grant(domain.NewPlatformAdminAssignment(platform, operator))

		mine := createUserBoundSession(t, d.stmts, projectID, alice)
		anonymous := createAnonymousSession(t, d.stmts, projectID)

		g := resolver.GraphFromPersisted(persisted)
		g.Assignments = assignments
		g.Memberships = []*domain.AuthzMembershipEdge{ownerEdge}
		g.ActiveUsers = map[resolver.UserKey]bool{}
		for _, u := range []string{alice, bob, admin, editor, viewer, stranger} {
			g.ActiveUsers[resolver.UserKey{ProjectID: projectID, UserID: u}] = true
		}
		for _, u := range []string{operator, owner} {
			g.ActiveUsers[resolver.UserKey{ProjectID: platform, UserID: u}] = true
		}
		g.ActiveTeams = map[resolver.TeamKey]bool{{ProjectID: platform, TeamID: ownerTeam}: true}
		g.Sessions = []resolver.OracleSession{
			{ProjectID: projectID, SessionID: mine.ID, UserID: alice},
			{ProjectID: projectID, SessionID: anonymous.ID},
		}

		type principal struct {
			id, home string
			kind     domain.AuthzPrincipalType
		}
		principals := []principal{
			{alice, projectID, domain.AuthzPrincipalTypeUser},
			{bob, projectID, domain.AuthzPrincipalTypeUser},
			{admin, projectID, domain.AuthzPrincipalTypeUser},
			{editor, projectID, domain.AuthzPrincipalTypeUser},
			{viewer, projectID, domain.AuthzPrincipalTypeUser},
			{stranger, projectID, domain.AuthzPrincipalTypeUser},
			{operator, platform, domain.AuthzPrincipalTypeUser},
			{owner, platform, domain.AuthzPrincipalTypeUser},
			{projectID, projectID, domain.AuthzPrincipalTypeSKProj},
		}
		relations := []string{domain.AuthzRelationSessionReader, domain.AuthzRelationSessionRevoker, domain.AuthzRelationSessionUser}
		allowed, denied := 0, 0
		for _, p := range principals {
			for _, sessionID := range []string{mine.ID, anonymous.ID} {
				for _, relation := range relations {
					req := resolver.Request{
						PrincipalType: p.kind, PrincipalID: p.id,
						ProjectID: projectID, HomeProjectID: p.home, PlatformProjectID: platform,
						ObjectType: domain.AuthzObjectTypeSession, Relation: relation, ResourceID: sessionID,
					}
					dec, err := resolver.New().Check(ctx, d.stmts, req)
					require.NoError(t, err)
					params := domain.AuthzCheckParams{
						ProjectID: projectID, PrincipalHomeProjectID: p.home, PlatformProjectID: platform,
						PrincipalType: p.kind, PrincipalID: p.id,
						ObjectType: domain.AuthzObjectTypeSession, Relation: relation, ResourceID: sessionID,
					}
					want := g.OracleSessionCheck(params)
					assert.Equalf(t, want, dec == resolver.DecisionAllow, "%s on %s: %s#%s decided %s", p.id, sessionID, "session", relation, dec)
					if want {
						allowed++
						continue
					}
					denied++
					if relation == domain.AuthzRelationSessionUser {
						assert.Equal(t, resolver.DecisionNotFound, dec, "%s: session#user answers no foothold", p.id)
						continue
					}
					wantDec := resolver.DecisionNotFound
					if g.OracleFootholdParams(params.SessionAdminParams()) {
						wantDec = resolver.DecisionForbidden
					}
					assert.Equalf(t, wantDec, dec, "%s on %s: session#%s", p.id, sessionID, relation)
				}
			}
		}
		assert.Positive(t, allowed, "the agreement covers allows")
		assert.Positive(t, denied, "the agreement covers denials")
	})
}
