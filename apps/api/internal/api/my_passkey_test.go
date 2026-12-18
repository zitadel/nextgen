package api

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// passkeyUserService answers the reads an enrollment makes before it starts
// and keeps what each was asked. Any other method panics.
type passkeyUserService struct {
	service.UserService
	reads int
	asked service.GetPasskeySignInInput
}

func (s *passkeyUserService) GetMyUser(_ context.Context, input service.GetMyUserInput) (*domain.User, error) {
	s.reads++
	return myUser(input.Self), nil
}

func (s *passkeyUserService) PasskeySignInEnabled(_ context.Context, input service.GetPasskeySignInInput) (bool, error) {
	s.asked = input
	return false, nil
}

// The handler reads the user once and hands its schema to the passkey sign-in
// check, which would otherwise read the user again.
func TestCreateMyPasskeyRegistration_ReadsTheUserOnce(t *testing.T) {
	t.Parallel()

	sid := "sess_1"
	ctx := context.WithValue(t.Context(), sessionTokenKey{}, &domain.Token{
		Type:      domain.TokenTypeSessionToken,
		ProjectID: "proj_1",
		SessionID: &sid,
		TokenID:   "tkn_1",
		UserID:    "user_1",
	})
	users := &passkeyUserService{}

	_, err := (&Handler{userService: users}).CreateMyPasskeyRegistration(ctx, api.CreateMyPasskeyRegistrationParams{})

	require.ErrorIs(t, err, domain.ErrUserPasskeyDisabled())
	assert.Equal(t, 1, users.reads)
	assert.Equal(t, service.GetPasskeySignInInput{ProjectID: "proj_1", UserID: "user_1", SchemaURL: "sch_1"}, users.asked)
}
