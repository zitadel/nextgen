package resolver

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/authz/compiler"
	"github.com/zitadel/nextgen/internal/authz/openfga"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestOracle_Session holds ADR 094 §3 in the oracle: a session is read and
// revoked by its own user, by an admin of its project (an owning team's
// admin included, ADR 099 §1) and by operators, and by nobody else: a plain
// member of the owning team holds nothing (ADR 099 §2).
func TestOracle_Session(t *testing.T) {
	model, err := openfga.ParseDSL(systemCatalogModel)
	require.NoError(t, err)
	out, err := compiler.Compile(model)
	require.NoError(t, err)

	const platform, project, other = "proj_platform", "proj_customer", "proj_other"
	const owningTeam = "team_owners"
	userRoleAssignment := func(projectID, userID, relation string) *domain.AuthzAssignment {
		a := &domain.AuthzAssignment{
			ProjectID: projectID, CatalogID: domain.SystemCatalogID,
			PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: userID,
			ObjectType: "project", Relation: relation,
		}
		a.ApplyScope(domain.NewProjectAssignmentScope())
		return a
	}
	owning := &domain.AuthzAssignment{
		ProjectID: project, CatalogID: domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeTeam, PrincipalID: owningTeam,
		ObjectType: "project", Relation: "team",
	}
	owning.ApplyScope(domain.NewProjectAssignmentScope())
	past := time.Now().Add(-time.Minute)
	lapsedAdmin := userRoleAssignment(project, "user_lapsed", domain.ProjectRoleAdmin)
	lapsedAdmin.ExpiresAt = &past

	g := GraphFromPersisted(out.Catalog.Persisted())
	g.Assignments = []*domain.AuthzAssignment{
		userRoleAssignment(project, "user_admin", domain.ProjectRoleAdmin),
		userRoleAssignment(project, "user_editor", domain.ProjectRoleEditor),
		userRoleAssignment(project, "user_viewer", domain.ProjectRoleViewer),
		userRoleAssignment(other, "user_alice", domain.ProjectRoleAdmin),
		lapsedAdmin,
		owning,
		domain.NewPlatformAdminAssignment(platform, "user_op"),
		domain.NewTeamRoleAssignment(platform, owningTeam, "user_owner", domain.ProjectRoleAdmin),
	}
	g.Memberships = []*domain.AuthzMembershipEdge{
		domain.NewUserTeamMembershipEdge(platform, owningTeam, "user_owner"),
		domain.NewUserTeamMembershipEdge(platform, owningTeam, "user_member"),
	}
	g.ActiveUsers = map[UserKey]bool{}
	for _, u := range []string{"user_alice", "user_bob", "user_admin", "user_editor", "user_viewer", "user_lapsed", "user_stranger"} {
		g.ActiveUsers[UserKey{ProjectID: project, UserID: u}] = true
	}
	g.ActiveUsers[UserKey{ProjectID: platform, UserID: "user_op"}] = true
	g.ActiveUsers[UserKey{ProjectID: platform, UserID: "user_owner"}] = true
	g.ActiveUsers[UserKey{ProjectID: platform, UserID: "user_member"}] = true
	g.ActiveTeams = activeTeams(platform, owningTeam)
	g.Sessions = []OracleSession{
		{ProjectID: project, SessionID: "sess_alice", UserID: "user_alice"},
		{ProjectID: project, SessionID: "sess_building"},
		{ProjectID: project, SessionID: "sess_inactive", UserID: "user_gone"},
	}

	type principal struct {
		name     string
		id, home string
		kind     domain.AuthzPrincipalType
	}
	alice := principal{"the session's user", "user_alice", project, domain.AuthzPrincipalTypeUser}
	bob := principal{"another user of the project", "user_bob", project, domain.AuthzPrincipalTypeUser}
	admin := principal{"a project admin", "user_admin", project, domain.AuthzPrincipalTypeUser}
	owner := principal{"an owning team's admin", "user_owner", platform, domain.AuthzPrincipalTypeUser}
	member := principal{"an owning team's plain member", "user_member", platform, domain.AuthzPrincipalTypeUser}
	op := principal{"a platform admin", "user_op", platform, domain.AuthzPrincipalTypeUser}
	editor := principal{"a project editor", "user_editor", project, domain.AuthzPrincipalTypeUser}
	viewer := principal{"a project viewer", "user_viewer", project, domain.AuthzPrincipalTypeUser}
	lapsed := principal{"an admin whose grant expired", "user_lapsed", project, domain.AuthzPrincipalTypeUser}
	stranger := principal{"a stranger", "user_stranger", project, domain.AuthzPrincipalTypeUser}
	gone := principal{"a deactivated session user", "user_gone", project, domain.AuthzPrincipalTypeUser}
	secret := principal{"the project's secret", project, project, domain.AuthzPrincipalTypeSKProj}
	g.Assignments = append(g.Assignments, func() *domain.AuthzAssignment {
		a := &domain.AuthzAssignment{
			ProjectID: project, CatalogID: domain.SystemCatalogID,
			PrincipalType: domain.AuthzPrincipalTypeSKProj, PrincipalID: project,
			ObjectType: "project", Relation: domain.ProjectRoleAdmin,
		}
		a.ApplyScope(domain.NewProjectAssignmentScope())
		return a
	}())

	ask := func(p principal, sessionID, relation string) bool {
		return g.OracleSessionCheck(domain.AuthzCheckParams{
			ProjectID: project, PrincipalHomeProjectID: p.home, PlatformProjectID: platform,
			PrincipalType: p.kind, PrincipalID: p.id,
			ObjectType: domain.AuthzObjectTypeSession, Relation: relation, ResourceID: sessionID,
		})
	}

	for _, relation := range []string{domain.AuthzRelationSessionReader, domain.AuthzRelationSessionRevoker} {
		t.Run(relation, func(t *testing.T) {
			for _, p := range []principal{alice, admin, owner, op, secret} {
				assert.True(t, ask(p, "sess_alice", relation), "%s holds %s", p.name, relation)
			}
			for _, p := range []principal{bob, editor, viewer, lapsed, stranger, gone, member} {
				assert.False(t, ask(p, "sess_alice", relation), "%s does not hold %s", p.name, relation)
			}
			assert.False(t, ask(alice, "sess_building", relation), "a session nobody signed in to is no one's own")
			assert.True(t, ask(admin, "sess_building", relation), "an admin reads every session of the project")
			assert.False(t, ask(gone, "sess_inactive", relation), "a deactivated user holds nothing, their own sessions included")
		})
	}

	t.Run("only the session's own user holds user", func(t *testing.T) {
		assert.True(t, ask(alice, "sess_alice", domain.AuthzRelationSessionUser))
		for _, p := range []principal{admin, op, secret, bob} {
			assert.False(t, ask(p, "sess_alice", domain.AuthzRelationSessionUser), p.name)
		}
	})

	t.Run("the session's user must be homed in the session's project", func(t *testing.T) {
		elsewhere := alice
		elsewhere.home = other
		assert.False(t, ask(elsewhere, "sess_alice", domain.AuthzRelationSessionReader),
			"a principal homed elsewhere with the same id is not the session's user")
	})

	t.Run("no closure from a project role reaches a session relation", func(t *testing.T) {
		for _, role := range domain.ProjectRoles {
			assert.False(t, g.implies("project", role, domain.AuthzObjectTypeSession, domain.AuthzRelationSessionReader), role)
		}
	})
}
