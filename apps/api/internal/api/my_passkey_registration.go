package api

import (
	"context"
	"encoding/json"
	"net/url"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// CreateMyPasskeyRegistration starts adding a passkey to the cookie's own
// user, once the auth attempt the request names proves it.
func (h *Handler) CreateMyPasskeyRegistration(ctx context.Context, req *api.CreateMyPasskeyRegistrationRequest, params api.CreateMyPasskeyRegistrationParams) (api.CreateMyPasskeyRegistrationRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}
	origin, err := h.ownPasskeyOrigin(ctx, self.ProjectID(), params.Origin)
	if err != nil {
		return nil, err
	}

	begun, err := h.authAttemptService.BeginMyPasskeyEnrollment(ctx, service.BeginMyPasskeyEnrollmentInput{
		Self:          self,
		AuthAttemptID: string(req.AuthAttemptID),
		Username:      req.Username.Value,
		DisplayName:   req.DisplayName.Value,
		RPID:          origin.Hostname(),
		RPOrigins:     []url.URL{origin},
	})
	if err != nil {
		return nil, err
	}

	var options api.CreateMyPasskeyRegistrationResponseOptions
	if err := json.Unmarshal(begun.Options, &options); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode creation options")
	}
	return &api.CreateMyPasskeyRegistrationResponse{
		RegistrationID: begun.RegistrationID,
		Options:        options,
	}, nil
}

// CompleteMyPasskeyRegistration verifies the browser's answer and stores the
// passkey for the cookie's own user, once the named auth attempt still proves
// it.
func (h *Handler) CompleteMyPasskeyRegistration(ctx context.Context, req *api.CompleteMyPasskeyRegistrationRequest, params api.CompleteMyPasskeyRegistrationParams) (api.CompleteMyPasskeyRegistrationRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}
	name := ""
	if raw, ok := req.Name.Get(); ok {
		if name, err = domain.NormalizePasskeyName(raw); err != nil {
			return nil, err
		}
	}
	attestation, err := req.Attestation.MarshalJSON()
	if err != nil {
		return nil, domain.ErrAuthAttemptInvalidProof()
	}

	finished, err := h.authAttemptService.FinishMyPasskeyEnrollment(ctx, service.FinishMyPasskeyEnrollmentInput{
		Self:           self,
		AuthAttemptID:  string(req.AuthAttemptID),
		RegistrationID: params.RegistrationID,
		Attestation:    attestation,
		Name:           name,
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

// ownPasskeyOrigin is the origin a ceremony on the user's own account runs
// on: the Origin header, or the host the request arrived at when a same-origin
// fetch sends none. It is held to the project's origins as a flow's is, and
// the caller never names it, so an attestation made elsewhere does not verify.
func (h *Handler) ownPasskeyOrigin(ctx context.Context, projectID string, header api.OptURI) (url.URL, error) {
	var origin url.URL
	admit := true
	if value, ok := header.Get(); ok {
		origin = value
	} else if claimed, vouched, ok := claimedOriginFromContext(ctx); ok {
		parsed, err := url.Parse(claimed)
		if err != nil {
			return url.URL{}, domain.ErrRequestInvalid().WithParent(err).WithMessage("The request's host is not a valid origin.")
		}
		origin, admit = *parsed, !vouched
	}
	if origin.Hostname() == "" {
		return url.URL{}, domain.ErrRequestInvalid().WithMessage("An Origin header with a host is required to add a passkey.")
	}
	if admit {
		if _, err := h.admitOrigin(ctx, projectID, origin.String()); err != nil {
			return url.URL{}, err
		}
	}
	return origin, nil
}
