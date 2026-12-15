package authz_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
)

func TestValidateAssignment_SKTeamProjectScope(t *testing.T) {
	t.Parallel()

	teamScope := domain.NewTeamAssignmentScope("team_1")
	ok := &domain.AuthzAssignment{
		PrincipalType: domain.AuthzPrincipalTypeSKTeam,
		ObjectType:    "user",
		Relation:      "read",
	}
	ok.ApplyScope(teamScope)
	require.NoError(t, authz.ValidateAssignment(ok))

	bad := &domain.AuthzAssignment{
		PrincipalType: domain.AuthzPrincipalTypeSKTeam,
		ObjectType:    "user",
		Relation:      "read",
	}
	bad.ApplyScope(domain.NewProjectAssignmentScope())
	assert.ErrorIs(t, authz.ValidateAssignment(bad), authz.ErrSKTeamProjectScope)

	projViewer := &domain.AuthzAssignment{
		PrincipalType: domain.AuthzPrincipalTypeSKTeam,
		ObjectType:    "project",
		Relation:      "viewer",
	}
	projViewer.ApplyScope(domain.NewProjectAssignmentScope())
	require.NoError(t, authz.ValidateAssignment(projViewer), "project.viewer is not team-bound")

	userRoleAssignment := &domain.AuthzAssignment{
		PrincipalType: domain.AuthzPrincipalTypeUser,
		ObjectType:    "user",
		Relation:      "read",
	}
	userRoleAssignment.ApplyScope(domain.NewProjectAssignmentScope())
	require.NoError(t, authz.ValidateAssignment(userRoleAssignment))
}

func TestValidateAssignment_PlatformShape(t *testing.T) {
	t.Parallel()

	require.NoError(t, authz.ValidateAssignment(domain.NewPlatformOperatorAssignment("proj_platform", "user_op")))

	team := domain.NewPlatformOperatorAssignment("proj_platform", "team_ops")
	team.PrincipalType = domain.AuthzPrincipalTypeTeam
	assert.ErrorIs(t, authz.ValidateAssignment(team), authz.ErrPlatformAssignmentShape, "a team roster must not mint operators")

	secret := domain.NewPlatformOperatorAssignment("proj_platform", "proj_platform")
	secret.PrincipalType = domain.AuthzPrincipalTypeSKProj
	assert.ErrorIs(t, authz.ValidateAssignment(secret), authz.ErrPlatformAssignmentShape)

	scoped := domain.NewPlatformOperatorAssignment("proj_platform", "user_op")
	scoped.ApplyScope(domain.NewTeamAssignmentScope("team_1"))
	assert.ErrorIs(t, authz.ValidateAssignment(scoped), authz.ErrPlatformAssignmentShape)
}

// TestValidateAssignment_PlatformProjectHasNoRoles holds ADR 099 §3: nobody
// is given a role on the platform project, nor does a team hold it; its
// admins are the platform admins. Platform roles and team roles, which live
// in the platform project's rows, stay.
func TestValidateAssignment_PlatformProjectHasNoRoles(t *testing.T) {
	t.Parallel()

	for _, relation := range []string{domain.ProjectRoleAdmin, domain.ProjectRoleEditor, domain.ProjectRoleViewer} {
		a := &domain.AuthzAssignment{
			ProjectID:     domain.PlatformProjectID,
			CatalogID:     domain.SystemCatalogID,
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_1",
			ObjectType:    "project",
			Relation:      relation,
		}
		a.ApplyScope(domain.NewProjectAssignmentScope())
		assert.ErrorIs(t, authz.ValidateAssignment(a), authz.ErrPlatformProjectAssignment, relation)
		a.ApplyScope(domain.NewTeamAssignmentScope("team_1"))
		assert.ErrorIs(t, authz.ValidateAssignment(a), authz.ErrPlatformProjectAssignment, "%s scoped to a team", relation)

		other := *a
		other.ProjectID = "proj_other"
		require.NoError(t, authz.ValidateAssignment(&other), "another project keeps its roles")
	}

	holds := domain.NewClaimTeamAssignment(domain.PlatformProjectID, "team_1")
	assert.ErrorIs(t, authz.ValidateAssignment(holds), authz.ErrPlatformProjectAssignment, "no team holds the platform project")

	require.NoError(t, authz.ValidateAssignment(domain.NewPlatformOperatorAssignment(domain.PlatformProjectID, "user_op")))
	require.NoError(t, authz.ValidateAssignment(domain.NewTeamAdminAssignment(domain.PlatformProjectID, "team_1", "user_1")))
}

// TestValidateAssignment_SessionsAreNeverAssigned holds escalation path 7 of
// ADR 094: nobody grants themselves session#reader on another user's session,
// and no assignment names a tupleset the resolver reads from a row.
func TestValidateAssignment_SessionsAreNeverAssigned(t *testing.T) {
	t.Parallel()

	for _, relation := range []string{"reader", "revoker", "user", "project"} {
		a := &domain.AuthzAssignment{
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   "user_mallory",
			ObjectType:    domain.AuthzObjectTypeSession,
			Relation:      relation,
		}
		a.ApplyScope(domain.NewResourceAssignmentScope("sess_alice"))
		assert.ErrorIs(t, authz.ValidateAssignment(a), authz.ErrImpliedAssignment, "session#%s", relation)
		a.ApplyScope(domain.NewProjectAssignmentScope())
		assert.ErrorIs(t, authz.ValidateAssignment(a), authz.ErrImpliedAssignment, "session#%s project-wide", relation)
	}

	for _, implied := range domain.AuthzImpliedTuplesets {
		a := &domain.AuthzAssignment{
			PrincipalType: domain.AuthzPrincipalTypeTeam,
			PrincipalID:   "team_1",
			ObjectType:    implied.ObjectType,
			Relation:      implied.Relation,
		}
		a.ApplyScope(domain.NewProjectAssignmentScope())
		assert.ErrorIs(t, authz.ValidateAssignment(a), authz.ErrImpliedAssignment, "%s#%s", implied.ObjectType, implied.Relation)
	}

	owningTeam := &domain.AuthzAssignment{
		PrincipalType: domain.AuthzPrincipalTypeTeam,
		PrincipalID:   "team_1",
		ObjectType:    "project",
		Relation:      "team",
	}
	owningTeam.ApplyScope(domain.NewProjectAssignmentScope())
	require.NoError(t, authz.ValidateAssignment(owningTeam), "project#team is stored, not implied")
}
