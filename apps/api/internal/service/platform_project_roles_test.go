package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// The platform project has no roles of its own (ADR 099 §3): every way to
// give one is refused with a 400 before anything is read or written, the
// identifier locator included, so its answer tells nothing about the address.
func TestPlatformProjectHasNoRolesOfItsOwn(t *testing.T) {
	t.Parallel()
	grants := service.NewRoleAssignmentService(nil, nil, domain.PlatformProjectID)

	for name, input := range map[string]service.CreateRoleAssignmentInput{
		"user id":    {UserID: "user_1"},
		"identifier": {Identifier: "someone@example.com"},
		"team id":    {TeamID: "team_1"},
		"team name":  {TeamName: "ops"},
	} {
		t.Run("role assignment by "+name, func(t *testing.T) {
			t.Parallel()
			input.ProjectID = domain.PlatformProjectID
			input.Relation = domain.ProjectRoleAdmin
			_, err := grants.Create(t.Context(), input)
			require.Error(t, err)
			assert.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
			assert.Contains(t, err.Error(), "no roles of its own")
		})
	}

	t.Run("an accepted invitation's role", func(t *testing.T) {
		t.Parallel()
		err := grants.WriteUserGrant(t.Context(), nil, domain.PlatformProjectID, "user_1", domain.ProjectRoleViewer)
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrRoleAssignmentInvalid())
	})

	t.Run("an invitation", func(t *testing.T) {
		t.Parallel()
		invitations := service.NewInvitationService(nil, nil, grants, nil, nil, "https://console.example.com", domain.PlatformProjectID)
		_, err := invitations.Create(t.Context(), service.CreateInvitationInput{
			ProjectID:     domain.PlatformProjectID,
			Type:          domain.InvitationTypeProjectMember,
			ProjectMember: &domain.InvitationProjectMember{Relation: domain.ProjectRoleViewer},
		})
		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrInvitationInvalid())
		assert.Contains(t, err.Error(), "no roles of its own")
	})
}
