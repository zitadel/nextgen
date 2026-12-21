package service_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A change that cannot be taken back goes ahead only for a recent sign-in.
func TestRecentSignInUserAction(t *testing.T) {
	t.Parallel()

	const (
		project = "proj_1"
		user    = "user_1"
		session = "sess_1"
	)
	signedIn := func(t *testing.T, ago time.Duration) *servicemocks.MockAllStatements {
		t.Helper()
		stmts := servicemocks.NewMockAllStatements(gomock.NewController(t))
		owner := user
		stmts.EXPECT().LockUserForDelete(gomock.Any(), project, user).Return(nil)
		stmts.EXPECT().GetSessionByID(gomock.Any(), project, session).Return(&domain.Session{
			ProjectID: project,
			ID:        session,
			UserID:    &owner,
			Factors:   []domain.AuthFactor{domain.SetAuthFactorPassword(time.Now().Add(-ago))},
		}, nil)
		return stmts
	}

	t.Run("a recent sign-in passes", func(t *testing.T) {
		t.Parallel()
		stmts := signedIn(t, time.Minute)
		stmts.EXPECT().GetUserPassword(gomock.Any(), gomock.Any()).Return(nil, database.NewNoRowFoundError(nil))

		require.NoError(t, service.NewRecentSignInUserAction(project, user, session).Apply(t.Context(), stmts))
	})

	t.Run("a sign-in outside the window is refused", func(t *testing.T) {
		t.Parallel()
		stmts := signedIn(t, domain.PersonalAccessTokenSignInWindow+time.Minute)

		err := service.NewRecentSignInUserAction(project, user, session).Apply(t.Context(), stmts)

		assert.ErrorIs(t, err, domain.ErrUserSignInRequired())
	})
}
