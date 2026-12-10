package api

import (
	"go.uber.org/mock/gomock"

	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
)

// mockStatements is servicemocks.NewMockAllStatements with the stop check
// (projectSecretRunning, docs/design/api/on-ramp.md §1) answered: every
// project is running, with no claim window. The stop check itself is pinned
// by the integration tests (claim_lifecycle_test.go).
func mockStatements(ctrl *gomock.Controller) *servicemocks.MockAllStatements {
	stmts := servicemocks.NewMockAllStatements(ctrl)
	stmts.EXPECT().GetProjectClaimWindowEnd(gomock.Any(), gomock.Any()).Return(nil, nil).AnyTimes()
	return stmts
}
