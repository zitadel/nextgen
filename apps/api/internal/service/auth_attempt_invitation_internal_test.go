package service_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestRefuseDurableSignIn_LocksUserBeforeCredentialRead(t *testing.T) {
	ctrl := gomock.NewController(t)
	stmts := mocks.NewMockAllStatements(ctrl)

	gomock.InOrder(
		stmts.EXPECT().LockUser(gomock.Any(), "proj", "user_1").Return(nil),
		stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
			ProjectID: "proj",
			ID:        "user_1",
			Metadata:  domain.UserMetadata{Status: domain.UserStatusActive},
		}, nil),
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil)),
		stmts.EXPECT().ListUserPasskeys(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.UserPasskey]{}, nil),
		stmts.EXPECT().ListIDPIdentityLinks(gomock.Any(), gomock.Any()).Return(&database.ListResult[*domain.IDPIdentityLink]{}, nil),
	)

	err := service.RefuseDurableSignIn(t.Context(), stmts, "proj", "user_1")
	require.NoError(t, err)
}

func TestRefuseDurableSignIn_DeactivatedUnderLock(t *testing.T) {
	ctrl := gomock.NewController(t)
	stmts := mocks.NewMockAllStatements(ctrl)

	stmts.EXPECT().LockUser(gomock.Any(), "proj", "user_1").Return(nil)
	stmts.EXPECT().GetUser(gomock.Any(), gomock.Any(), gomock.Any()).Return(&domain.User{
		ProjectID: "proj",
		ID:        "user_1",
		Metadata:  domain.UserMetadata{Status: domain.UserStatusDeactivated},
	}, nil)

	err := service.RefuseDurableSignIn(t.Context(), stmts, "proj", "user_1")
	assert.ErrorIs(t, err, domain.ErrInvitationUserNotActive())
}
