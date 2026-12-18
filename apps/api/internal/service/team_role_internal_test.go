package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestHeldTeamRole(t *testing.T) {
	now := time.Now()
	past := now.Add(-time.Minute)
	future := now.Add(time.Hour)
	role := func(teamID, relation string, change func(*domain.AuthzAssignment)) *domain.AuthzAssignment {
		a := domain.NewTeamRoleAssignment("proj_1", teamID, "user_1", relation)
		if change != nil {
			change(a)
		}
		return a
	}

	for _, tc := range []struct {
		name string
		held []*domain.AuthzAssignment
		want string
	}{
		{"none held", nil, ""},
		{"the role held there", []*domain.AuthzAssignment{role("team_a", domain.ProjectRoleViewer, nil)}, domain.ProjectRoleViewer},
		{"a role on another team is not this one's", []*domain.AuthzAssignment{role("team_b", domain.ProjectRoleAdmin, nil)}, ""},
		{"admin wins over the others", []*domain.AuthzAssignment{
			role("team_a", domain.ProjectRoleViewer, nil),
			role("team_a", domain.ProjectRoleAdmin, nil),
			role("team_a", domain.ProjectRoleEditor, nil),
		}, domain.ProjectRoleAdmin},
		{"a revoked admin holds nothing", []*domain.AuthzAssignment{
			role("team_a", domain.ProjectRoleAdmin, func(a *domain.AuthzAssignment) { a.RevokedAt = &past }),
		}, ""},
		{"an expired admin falls back to what still holds", []*domain.AuthzAssignment{
			role("team_a", domain.ProjectRoleAdmin, func(a *domain.AuthzAssignment) { a.ExpiresAt = &past }),
			role("team_a", domain.ProjectRoleEditor, func(a *domain.AuthzAssignment) { a.ExpiresAt = &future }),
		}, domain.ProjectRoleEditor},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, heldTeamRole(tc.held, "team_a", now))
		})
	}
}
