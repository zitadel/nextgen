package service_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A cell waits for the platform's answer, so the teams of a person of many
// teams are read in pages, not one statement for each.
func TestPlatformAccess_HoldableTeamsReadsTheTeamsInPages(t *testing.T) {
	t.Parallel()
	stmts := servicemocks.NewMockAllStatements(gomock.NewController(t))
	memberships := &database.ListResult[*domain.TeamMembership]{}
	want := make([]domain.HoldableTeam, 1200)
	for i := range want {
		want[i].ID = fmt.Sprintf("team_%04d", i)
		memberships.Items = append(memberships.Items, &domain.TeamMembership{TeamID: want[i].ID, Status: domain.MembershipStatusActive})
	}
	stmts.EXPECT().ListTeamMemberships(gomock.Any(), gomock.Any()).Return(memberships, nil)
	stmts.EXPECT().ListAuthzAssignments(gomock.Any(), "proj_platform", domain.AuthzPrincipalTypeUser, "user_1", false).Return(nil, nil)
	var pages int
	stmts.EXPECT().ListTeams(gomock.Any(), gomock.Any()).DoAndReturn(
		func(context.Context, *database.ListOptions[domain.TeamField]) (*database.ListResult[*domain.Team], error) {
			from := pages * 500
			pages++
			page := &database.ListResult[*domain.Team]{}
			for _, team := range want[from:min(from+500, len(want))] {
				page.Items = append(page.Items, &domain.Team{ID: team.ID, Status: domain.TeamStatusActive})
			}
			return page, nil
		}).Times(3)

	got, err := service.NewPlatformAccess("proj_platform").HoldableTeams(t.Context(), stmts, "user_1")

	require.NoError(t, err)
	assert.Equal(t, want, got)
}
