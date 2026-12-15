package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A role assignment's events say what the role is on, so a team's admin, the
// project's admin and a platform admin read apart.
func TestRoleAssignmentPayloadNamesItsTarget(t *testing.T) {
	t.Parallel()

	team := NewTeamRoleAssignment("proj_platform", "team_1", "user_1", ProjectRoleAdmin)
	assert.Equal(t, RoleAssignmentCreatedPayload{
		PrincipalType: "user", PrincipalID: "user_1", Role: "admin", Resource: "team", TeamID: "team_1",
	}, NewRoleAssignmentCreatedPayload(team))

	platform := NewPlatformAdminAssignment("proj_platform", "user_2")
	assert.Equal(t, RoleAssignmentDeletedPayload{
		PrincipalType: "user", PrincipalID: "user_2", Role: "admin", Resource: "platform",
	}, NewRoleAssignmentDeletedPayload(platform))
}
