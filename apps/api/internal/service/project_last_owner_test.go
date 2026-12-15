package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

func TestEnsureProjectOwnerRemains_PassesTheTeamToBothQueries(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		teamID  string
		losing  []string
		wantErr bool
	}{
		{name: "every team, another member remains", teamID: ""},
		{name: "every team, the last member", teamID: "", losing: []string{"proj_1"}, wantErr: true},
		{name: "one team, another member remains", teamID: "team_1"},
		{name: "one team, the last member", teamID: "team_1", losing: []string{"proj_1"}, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctrl := gomock.NewController(t)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			gomock.InOrder(
				stmts.EXPECT().ListProjectsOwnedThroughMember(gomock.Any(), "user_1", tc.teamID).Return([]string{"proj_1"}, nil),
				stmts.EXPECT().LockProject(gomock.Any(), "proj_1"),
				stmts.EXPECT().ListProjectsLosingLastOwner(gomock.Any(), "user_1", tc.teamID).Return(tc.losing, nil),
			)

			err := service.EnsureProjectOwnerRemains(t.Context(), stmts, "user_1", tc.teamID)
			if tc.wantErr {
				assert.ErrorIs(t, err, domain.ErrProjectLastOwner(nil))
				return
			}
			assert.NoError(t, err)
		})
	}
}
