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
	require.NoError(t, h.EnsureServiceDB(t).Statements().CreateAuthzAssignment(t.Context(), asgn))
	return asgn
}

// SeedOwningTeam writes the owning-team assignment claim/complete writes
// (ADR 046 §1), binding a team to the project's `team` relation. It is the
// shape that makes a claimer an operator: the seeded catalog resolves
// `project.admin` for the team's members through `member from team`, and admin
// closes to editor and viewer (ADR 054 §5). A test that seeds a direct user
// grant instead would not exercise that tuple-to-userset path. A project holds
// one active owning team, so a caller seeding a project it does not delete
// revokes the returned assignment.
func (h *Harness) SeedOwningTeam(t testing.TB, projectID, teamID string) *domain.AuthzAssignment {
	t.Helper()
	asgn := domain.NewClaimTeamAssignment(projectID, teamID)
	require.NoError(t, h.EnsureServiceDB(t).Statements().CreateAuthzAssignment(t.Context(), asgn))
	return asgn
}

// SeedAPIApprover writes the approver grant createGrant writes for a user of
// the project on the API with identifier api (agent-authority.md §3),
// without the claim and approval that creating one over the API asks for.
func (h *Harness) SeedAPIApprover(t testing.TB, projectID, api, userID string) *domain.AuthzAssignment {
	t.Helper()
	asgn := &domain.AuthzAssignment{
		ProjectID:     projectID,
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   userID,
		ObjectType:    domain.AuthzObjectTypeAPI,
		Relation:      domain.AuthzRelationAPIApprover,
	}
	asgn.ApplyScope(domain.NewResourceAssignmentScope(api))
	require.NoError(t, h.EnsureServiceDB(t).Statements().CreateAuthzAssignment(t.Context(), asgn))
	return asgn
}
