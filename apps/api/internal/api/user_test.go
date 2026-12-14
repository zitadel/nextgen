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

// renameUserService keeps the name of each rename it is asked for.
type renameUserService struct {
	service.UserService
	asked []string
}

func (s *renameUserService) RenameMyPasskey(_ context.Context, input service.RenameMyPasskeyInput) (*domain.UserPasskey, error) {
	s.asked = append(s.asked, input.Name)
	return &domain.UserPasskey{}, nil
}

// A rename is held to the passkey name rule: the name it stores has no
// surrounding spaces, and a blank one never reaches the service.
func TestUpdateMyPasskey_HoldsTheNameToTheRule(t *testing.T) {
	t.Parallel()

	sid := "sess_1"
	ctx := context.WithValue(t.Context(), sessionTokenKey{}, &domain.Token{
		Type:      domain.TokenTypeSessionToken,
		ProjectID: "proj_1",
		SessionID: &sid,
		TokenID:   "tkn_1",
		UserID:    "user_1",
	})

	t.Run("a blank name is refused before the service", func(t *testing.T) {
		t.Parallel()
		users := &renameUserService{}

		_, err := (&Handler{userService: users}).UpdateMyPasskey(ctx, &api.UpdateMyPasskeyRequest{Name: "   "}, api.UpdateMyPasskeyParams{})

		require.ErrorIs(t, err, domain.ErrRequestInvalid())
		assert.Empty(t, users.asked)
	})

	t.Run("the name is stored trimmed", func(t *testing.T) {
		t.Parallel()
		users := &renameUserService{}

		_, err := (&Handler{userService: users}).UpdateMyPasskey(ctx, &api.UpdateMyPasskeyRequest{Name: "  Work laptop  "}, api.UpdateMyPasskeyParams{})

		require.NoError(t, err)
		assert.Equal(t, []string{"Work laptop"}, users.asked)
	})
}
