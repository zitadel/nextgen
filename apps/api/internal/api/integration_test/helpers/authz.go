//go:build postgres_integration || sqlite_integration

package helpers

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
)

// SeedProjectViewer writes a project-scoped viewer assignment and returns it,
// so a caller that needs to revoke or inspect the grant has its minted id.
// Viewer is the weakest role: it passes read checks only. A caller that has to
// write through the session needs SeedProjectAdmin.
func (h *Harness) SeedProjectViewer(t testing.TB, projectID, userID string) *domain.AuthzAssignment {
	t.Helper()
	return h.seedProjectRole(t, projectID, userID, domain.ProjectRoleViewer)
}

// SeedProjectEditor writes a project-scoped editor assignment: it passes read
// and write checks, but not admin ones such as minting or revoking grants.
func (h *Harness) SeedProjectEditor(t testing.TB, projectID, userID string) *domain.AuthzAssignment {
	t.Helper()
	return h.seedProjectRole(t, projectID, userID, domain.ProjectRoleEditor)
}

// SeedProjectAdmin writes a project-scoped admin assignment: the strongest
// role, which the seeded catalog closes to editor and viewer (ADR 054 §5).
func (h *Harness) SeedProjectAdmin(t testing.TB, projectID, userID string) *domain.AuthzAssignment {
	t.Helper()
	return h.seedProjectRole(t, projectID, userID, domain.ProjectRoleAdmin)
}

func (h *Harness) seedProjectRole(t testing.TB, projectID, userID, relation string) *domain.AuthzAssignment {
	t.Helper()
	asgn := &domain.AuthzAssignment{
		ProjectID:     projectID,
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   userID,
		ObjectType:    "project",
		Relation:      relation,
	}
	asgn.ApplyScope(domain.NewProjectAssignmentScope())
	// A platform user's role on a project is written by the platform's
	// access store (ADR 102 §4); CreateAuthzAssignment refuses it.
	require.NoError(t, h.EnsureServiceDB(t).Statements().CreatePlatformGrant(t.Context(), asgn))
	return asgn
}

// SeedOwningTeam writes the owning-team assignment claim/complete writes
// (ADR 046 §1), binding a team to the project's `team` relation. It is the
// shape that makes a claimer an operator: the seeded catalog resolves
// `project.admin` for the team's admins through `admin from team` (ADR 099
// §1), and admin closes to editor and viewer (ADR 054 §5). A test that seeds a direct user
// grant instead would not exercise that tuple-to-userset path. A project holds
// one active owning team, so a caller seeding a project it does not delete
// revokes the returned assignment.
func (h *Harness) SeedOwningTeam(t testing.TB, projectID, teamID string) *domain.AuthzAssignment {
	t.Helper()
	asgn := domain.NewClaimTeamAssignment(projectID, teamID)
	require.NoError(t, h.EnsureServiceDB(t).Statements().CreatePlatformGrant(t.Context(), asgn))
	return asgn
}

// SeedTeamRole gives userID the role (admin, editor or viewer) on the team
// teamID of projectID, the team's home project (ADR 099 §1). No operation
// gives team roles yet besides creating a team, so tests seed them here.
// Membership alone gives nothing on the projects a team holds (ADR 099 §2).
func (h *Harness) SeedTeamRole(t testing.TB, projectID, teamID, userID, role string) *domain.AuthzAssignment {
	t.Helper()
	asgn := domain.NewTeamRoleAssignment(projectID, teamID, userID, role)
	require.NoError(t, h.EnsureServiceDB(t).Statements().CreateAuthzAssignment(t.Context(), asgn))
	return asgn
}
