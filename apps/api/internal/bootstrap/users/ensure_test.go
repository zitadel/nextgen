package users

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
	"go.uber.org/mock/gomock"
)

type ensureTestTx struct {
	stmts *servicemocks.MockAllStatements
}

func (t ensureTestTx) Statements() service.AllStatements { return t.stmts }

func TestEnsureTeam(t *testing.T) {
	readErr := errors.New("connection refused")
	uniqueErr := database.NewUniqueError("teams", "uq_teams_project_name", nil)

	tests := []struct {
		name string
		// expect declares the reads and writes the case allows; an unexpected
		// CreateTeam fails the test on its own.
		expect  func(*servicemocks.MockPool, *servicemocks.MockAllStatements)
		wantErr error
	}{
		{
			name: "existing team is not recreated",
			expect: func(pool *servicemocks.MockPool, stmts *servicemocks.MockAllStatements) {
				pool.EXPECT().Statements().Return(stmts).AnyTimes()
				stmts.EXPECT().GetTeamByID(gomock.Any(), "proj_1", "team_1").
					Return(&domain.Team{ProjectID: "proj_1", ID: "team_1"}, nil)
			},
		},
		{
			name: "missing team is created",
			expect: func(pool *servicemocks.MockPool, stmts *servicemocks.MockAllStatements) {
				pool.EXPECT().Statements().Return(stmts).AnyTimes()
				stmts.EXPECT().GetTeamByID(gomock.Any(), "proj_1", "team_1").
					Return(nil, database.NewNoRowFoundError(errors.New("no rows")))
				pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
					func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
						return fn(ctx, ensureTestTx{stmts: stmts})
					})
				stmts.EXPECT().CreateTeam(gomock.Any(), &domain.Team{
					ProjectID: "proj_1",
					ID:        "team_1",
					Name:      "team-team_1",
				}).Return(nil)
				stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).Return(nil)
			},
		},
		{
			name: "read failure is returned instead of creating",
			expect: func(pool *servicemocks.MockPool, stmts *servicemocks.MockAllStatements) {
				pool.EXPECT().Statements().Return(stmts).AnyTimes()
				stmts.EXPECT().GetTeamByID(gomock.Any(), "proj_1", "team_1").
					Return(nil, readErr)
			},
			wantErr: readErr,
		},
		{
			name: "team created concurrently is accepted",
			expect: func(pool *servicemocks.MockPool, stmts *servicemocks.MockAllStatements) {
				pool.EXPECT().Statements().Return(stmts).AnyTimes()
				gomock.InOrder(
					stmts.EXPECT().GetTeamByID(gomock.Any(), "proj_1", "team_1").
						Return(nil, database.NewNoRowFoundError(errors.New("no rows"))),
					stmts.EXPECT().CreateTeam(gomock.Any(), gomock.Any()).Return(uniqueErr),
					stmts.EXPECT().GetTeamByID(gomock.Any(), "proj_1", "team_1").
						Return(&domain.Team{ProjectID: "proj_1", ID: "team_1"}, nil),
				)
				pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
					func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
						return fn(ctx, ensureTestTx{stmts: stmts})
					})
			},
		},
		{
			// The name index fired, so the team is still missing.
			name: "unique violation leaving the team missing is returned",
			expect: func(pool *servicemocks.MockPool, stmts *servicemocks.MockAllStatements) {
				pool.EXPECT().Statements().Return(stmts).AnyTimes()
				gomock.InOrder(
					stmts.EXPECT().GetTeamByID(gomock.Any(), "proj_1", "team_1").
						Return(nil, database.NewNoRowFoundError(errors.New("no rows"))),
					stmts.EXPECT().CreateTeam(gomock.Any(), gomock.Any()).Return(uniqueErr),
					stmts.EXPECT().GetTeamByID(gomock.Any(), "proj_1", "team_1").
						Return(nil, database.NewNoRowFoundError(errors.New("no rows"))),
				)
				pool.EXPECT().Transaction(gomock.Any(), gomock.Any()).DoAndReturn(
					func(ctx context.Context, fn func(context.Context, service.Statementer[service.AllStatements]) error) error {
						return fn(ctx, ensureTestTx{stmts: stmts})
					})
			},
			wantErr: uniqueErr,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			pool := servicemocks.NewMockPool(ctrl)
			stmts := servicemocks.NewMockAllStatements(ctrl)
			tt.expect(pool, stmts)

			err := ensureTeam(t.Context(), service.NewPool(pool), "proj_1", "team_1")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}
