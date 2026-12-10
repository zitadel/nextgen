package service_test

import (
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// expectNoAppLinks lets a token issue look for the user's application links
// (app_sub) and find none, so it reads no release for them.
func expectNoAppLinks(stmts *servicemocks.MockAllStatements) {
	stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).
		Return(&database.ListResult[*domain.IDPIdentityLink]{}, nil).AnyTimes()
}
