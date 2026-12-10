package api

import (
	"context"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/flowengine"
	"github.com/zitadel/nextgen/internal/service"
)

// VouchFlow is an application's server confirming who is signed in to it, on
// the flow the browser's cookie holds (docs/design/api/on-ramp.md §2). The
// flow id alone gets nothing: the request carries the flow's sealed cookie,
// which the application's sign-in page forwards from the browser, and the
// flow must have started on an origin the project admits. A flow that is not
// so is 404, like one that does not exist.
func (h *Handler) VouchFlow(ctx context.Context, req *api.VouchFlowRequest, params api.VouchFlowParams) (api.VouchFlowRes, error) {
	state, err := h.openState(ctx, FlowCookie(ctx, params.FlowID))
	if err != nil {
		if domain.IsServerFault(err) {
			return nil, err
		}
		return nil, domain.ErrFlowNotFound().WithParent(err)
	}
	bindFlowRequest(ctx, state)
	if state.ID != params.FlowID {
		return nil, domain.ErrFlowNotFound()
	}
	// The flow's own browser started it on one of the project's origins. A
	// flow started without an Origin (a native client, a script) is never
	// vouched for: its cookie did not come from a page of the project.
	if state.Origin == "" {
		return nil, domain.ErrFlowNotFound()
	}
	if err := h.admitOrigin(ctx, state.ProjectID, state.Origin); err != nil {
		if domain.IsServerFault(err) {
			return nil, err
		}
		return nil, domain.ErrFlowNotFound().WithParent(err)
	}
	ctx, err = h.withSealedRuntime(ctx, state.ProjectID, state.DeploymentID, state.ReleaseID)
	if err != nil {
		return nil, err
	}
	creds, err := clientBasicFromContext(ctx)
	if err != nil {
		return nil, domain.ErrVouchClientUnauthorized()
	}
	result, outcome, err := h.flowService.Vouch(ctx, service.VouchFlowRequest{
		State:        state,
		ClientID:     creds.clientID,
		ClientSecret: creds.secret,
		User: flowengine.VouchedUser{
			ID:            req.User.ID,
			Email:         req.User.Email.Or(""),
			EmailVerified: req.User.EmailVerified.Or(false),
			Name:          req.User.Name.Or(""),
		},
	})
	if err != nil {
		return nil, normalizeFlowError(err)
	}
	terminal := result.Step != nil && result.Step.Complete != nil
	flow := h.buildFlowResponse(ctx, result, terminal)
	cookieValue, err := h.sealState(ctx, result.State)
	if err != nil {
		return nil, err
	}
	return &api.VouchFlowResponseHeaders{
		SetCookie:    continueFlowSetCookies(ctx, state.ID, result.State.ID, cookieValue, terminal),
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response: api.VouchFlowResponse{
			ID:                    flow.ID,
			SessionID:             flow.SessionID,
			SessionToken:          flow.SessionToken,
			Step:                  flow.Step,
			Branding:              flow.Branding,
			Client:                flow.Client,
			RedirectURI:           flow.RedirectURI,
			HandoffToken:          flow.HandoffToken,
			HandoffTokenExpiresAt: flow.HandoffTokenExpiresAt,
			Vouch: api.VouchFlowResponseVouch{
				UserID:  api.UserID(outcome.UserID),
				Created: outcome.Created,
			},
		},
	}, nil
}

func vouchErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrVouchInvalid("").Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrVouchClientUnauthorized().Code:
		return errorResponseWithStatusCode(http.StatusUnauthorized, err)
	case domain.ErrVouchNotAllowed().Code, domain.ErrVouchUserInactive().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrVouchUserUnknown().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrVouchEmailTaken().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
