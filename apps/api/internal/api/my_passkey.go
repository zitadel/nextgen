package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/service"
)

// DeleteMyPasskey removes one of the cookie's own passkeys, unless it is the
// only way the user can sign in. It needs a recent sign-in.
func (h *Handler) DeleteMyPasskey(ctx context.Context, params api.DeleteMyPasskeyParams) (api.DeleteMyPasskeyRes, error) {
	self, err := requireSelf(ctx, params.ProjectID)
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}
	ctx, err = h.withSignInMethodsRuntime(ctx, self.ProjectID())
	if err != nil {
		return nil, err
	}
	err = h.userService.DeleteMyPasskey(ctx, service.DeleteMyPasskeyInput{
		Self:      self,
		PasskeyID: string(params.PasskeyID),
	})
	if err != nil {
		return nil, err
	}
	return &api.DeleteMyPasskeyNoContent{}, nil
}
