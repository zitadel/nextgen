package api

import (
	"context"
	"encoding/json"
	"net/url"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// CreateMyPasskeyRegistration starts the enrollment ceremony of
// CreateUserPasskeyRegistration for the cookie's own user. The caller is a
// browser, so the relying party comes from its Origin, never from the body.
// It needs a recent sign-in: a passkey is a new way into the account.
func (h *Handler) CreateMyPasskeyRegistration(ctx context.Context, params api.CreateMyPasskeyRegistrationParams) (api.CreateMyPasskeyRegistrationRes, error) {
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
	if err := h.requirePasskeySignIn(ctx, self); err != nil {
		return nil, err
	}
	origin, err := h.ownPasskeyOrigin(ctx, self.ProjectID(), params.Origin)
	if err != nil {
		return nil, err
	}
	if err := h.requireRecentSignIn(ctx, self); err != nil {
		return nil, err
	}
	user, err := h.userService.GetMyUser(ctx, service.GetMyUserInput{Self: self})
	if err != nil {
		return nil, err
	}
	input := service.BeginPasskeyEnrollmentInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
		RPID:      origin.Hostname(),
		RPOrigins: []url.URL{origin},
	}
	if user.Ref != nil {
		input.Username, input.DisplayName = user.Ref.Identifier, user.Ref.Display
	}
	begun, err := h.authAttemptService.BeginPasskeyEnrollment(ctx, input)
	if err != nil {
		return nil, err
	}
	var options api.BeginUserPasskeyRegistrationResponseOptions
	if err := json.Unmarshal(begun.Options, &options); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode creation options")
	}
	return &api.BeginUserPasskeyRegistrationResponse{
		RegistrationID: begun.RegistrationID,
		Options:        options,
	}, nil
}

// CompleteMyPasskeyRegistration verifies the attestation of a ceremony the
// cookie's own user started and stores the passkey. A ceremony of another
// user is refused by the service.
func (h *Handler) CompleteMyPasskeyRegistration(ctx context.Context, req *api.FinishUserPasskeyRegistrationRequest, params api.CompleteMyPasskeyRegistrationParams) (api.CompleteMyPasskeyRegistrationRes, error) {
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
	if err := h.requirePasskeySignIn(ctx, self); err != nil {
		return nil, err
	}
	if err := h.requireRecentSignIn(ctx, self); err != nil {
		return nil, err
	}
	attestation, err := req.Attestation.MarshalJSON()
	if err != nil {
		return nil, domain.ErrAuthAttemptInvalidProof()
	}
	finished, err := h.authAttemptService.FinishPasskeyEnrollment(ctx, service.FinishPasskeyEnrollmentInput{
		ProjectID:      self.ProjectID(),
		RegistrationID: string(params.RegistrationID),
		UserID:         self.UserID(),
		Attestation:    attestation,
		Name:           req.Name.Value,
	})
	if err != nil {
		return nil, err
	}
	return &api.FinishUserPasskeyRegistrationResponse{
		ID:        finished.PasskeyID,
		Name:      finished.Name,
		CreatedAt: finished.CreatedAt,
	}, nil
}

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
		SessionID: requestSessionID(ctx),
		PasskeyID: string(params.PasskeyID),
	})
	if err != nil {
		return nil, err
	}
	return &api.DeleteMyPasskeyNoContent{}, nil
}

// ownPasskeyOrigin is the origin a person registers a passkey on: the
// request's Origin header, which the project must admit. A browser sends it on
// every POST, so a request without one is not a browser's and has no relying
// party to register with.
func (h *Handler) ownPasskeyOrigin(ctx context.Context, projectID string, header api.OptURI) (url.URL, error) {
	origin, ok := header.Get()
	if !ok || origin.Hostname() == "" {
		return url.URL{}, domain.ErrRequestInvalid().WithMessage("An Origin header with a host is required to register a passkey.")
	}
	if err := h.admitOrigin(ctx, projectID, origin.String()); err != nil {
		return url.URL{}, err
	}
	return origin, nil
}

// requirePasskeySignIn refuses a passkey change while the user's schema, in the
// release that serves the request, turns passkey sign-in off.
func (h *Handler) requirePasskeySignIn(ctx context.Context, self domain.Self) error {
	enabled, err := h.userService.PasskeySignInEnabled(ctx, service.GetPasswordInput{ProjectID: self.ProjectID(), UserID: self.UserID()})
	if err != nil {
		return err
	}
	if !enabled {
		return domain.ErrUserPasskeyDisabled()
	}
	return nil
}

// requireRecentSignIn refuses unless the session of the request's cookie
// signed in recently.
func (h *Handler) requireRecentSignIn(ctx context.Context, self domain.Self) error {
	return h.userService.RequireRecentSignIn(ctx, service.RecentSignInInput{
		Self:      self,
		SessionID: requestSessionID(ctx),
	})
}

// requestSessionID is the session the request's cookie stands for, or an
// empty string, which no sign-in check accepts.
func requestSessionID(ctx context.Context) string {
	token, ok := sessionTokenFromContext(ctx)
	if !ok || token.Type != domain.TokenTypeSessionToken || token.SessionID == nil {
		return ""
	}
	return *token.SessionID
}
