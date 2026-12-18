package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// A person renames a passkey of theirs, and the rename is recorded with the
// passkey's ID and never with its name.
func TestRenamePasskeyUserAction(t *testing.T) {
	t.Parallel()

	const (
		project = "proj_1"
		user    = "user_1"
		session = "sess_1"
		passkey = "upk_1"
	)
	noRow := database.NewNoRowFoundError(nil)
	rename := func(t *testing.T) *service.RenamePasskeyUserAction {
		t.Helper()
		return service.NewRenamePasskeyUserAction(project, user, session, passkey, "Work laptop")
	}

	t.Run("a passkey the user does not have is not found", func(t *testing.T) {
		t.Parallel()
		stmts := servicemocks.NewMockAllStatements(gomock.NewController(t))
		stmts.EXPECT().UpdateUserPasskey(gomock.Any(), gomock.Any(), gomock.Any()).Return(noRow)

		assert.ErrorIs(t, rename(t).Apply(t.Context(), stmts), domain.ErrUserPasskeyNotFound())
	})

	t.Run("a store failure is an internal error and records nothing", func(t *testing.T) {
		t.Parallel()
		stmts := servicemocks.NewMockAllStatements(gomock.NewController(t))
		stmts.EXPECT().UpdateUserPasskey(gomock.Any(), gomock.Any(), gomock.Any()).Return(errors.New("connection lost"))

		assert.Error(t, rename(t).Apply(t.Context(), stmts))
	})

	t.Run("the rename is recorded with the passkey's ID only", func(t *testing.T) {
		t.Parallel()
		stmts := servicemocks.NewMockAllStatements(gomock.NewController(t))
		stmts.EXPECT().UpdateUserPasskey(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil)
		events := &[]*domain.Event{}
		stmts.EXPECT().InsertEvent(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, ev *domain.Event) error {
			*events = append(*events, ev)
			return nil
		})

		require.NoError(t, rename(t).Apply(t.Context(), stmts))
		require.Len(t, *events, 1)
		event := (*events)[0]
		assert.Equal(t, domain.EventTypeAuthFactorPasskeyRenamed, event.EventType)
		assert.Equal(t, project, event.ProjectID)
		require.NotNil(t, event.UserID)
		assert.Equal(t, user, *event.UserID)
		require.NotNil(t, event.EntityType)
		assert.Equal(t, "user_passkey", *event.EntityType)
		require.NotNil(t, event.EntityID)
		assert.Equal(t, passkey, *event.EntityID)
		require.NotNil(t, event.SessionID)
		assert.Equal(t, session, *event.SessionID)
		assert.JSONEq(t, `{"user_id":"user_1","factor_id":"upk_1"}`, string(event.Payload))
	})
}
