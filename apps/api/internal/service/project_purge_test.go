package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

func TestProjectsPurge_Perform(t *testing.T) {
	t.Parallel()

	newPurge := func(t *testing.T) (*service.ProjectsPurge, *servicemocks.MockAllStatements) {
		ctrl := gomock.NewController(t)
		stmts := servicemocks.NewMockAllStatements(ctrl)
		pool := servicemocks.NewMockStatementPool(ctrl)
		pool.EXPECT().Statements().Return(stmts).AnyTimes()
		return service.NewProjectsPurge(pool), stmts
	}

	t.Run("empties the large tables before it deletes the project", func(t *testing.T) {
		t.Parallel()
		purge, stmts := newPurge(t)
		stmts.EXPECT().ListDeletedProjectIDs(gomock.Any()).Return([]string{"proj_a"}, nil)
		gomock.InOrder(
			stmts.EXPECT().DeleteDeletedProjectRows(gomock.Any(), "proj_a", gomock.Any()).Return(int64(1500), nil).Call,
			stmts.EXPECT().DeleteDeletedProjectRows(gomock.Any(), "proj_a", gomock.Any()).Return(int64(1), nil).Call,
			stmts.EXPECT().DeleteDeletedProjectRows(gomock.Any(), "proj_a", gomock.Any()).Return(int64(0), nil).Call,
			stmts.EXPECT().DeleteProjectByID(gomock.Any(), "proj_a").Return(true, nil).Call,
		)
		require.NoError(t, purge.Perform(t.Context()))
	})

	t.Run("one that fails keeps its mark and does not stop the next", func(t *testing.T) {
		t.Parallel()
		purge, stmts := newPurge(t)
		stmts.EXPECT().ListDeletedProjectIDs(gomock.Any()).Return([]string{"proj_a", "proj_b"}, nil)
		stmts.EXPECT().DeleteDeletedProjectRows(gomock.Any(), "proj_a", gomock.Any()).Return(int64(0), assert.AnError)
		stmts.EXPECT().DeleteDeletedProjectRows(gomock.Any(), "proj_b", gomock.Any()).Return(int64(0), nil)
		stmts.EXPECT().DeleteProjectByID(gomock.Any(), "proj_b").Return(true, nil)
		require.ErrorIs(t, purge.Perform(t.Context()), assert.AnError)
	})
}
