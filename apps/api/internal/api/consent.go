package api

import (
	"context"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// ListMyConsents lists what the signed-in person consented to OAuth clients
// doing (ADR 082, amendment of 2026-12-02).
func (h *Handler) ListMyConsents(ctx context.Context, params api.ListMyConsentsParams) (api.ListMyConsentsRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	ctx, err = h.withPrimaryRuntime(ctx, self.ProjectID())
	if err != nil {
		return nil, err
	}
	consents, nextPage, err := h.consentService.ListMine(ctx, service.ListMyConsentsInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
		PageToken: string(params.PageToken.Value),
		Limit:     int(params.Limit.Value),
	})
	if err != nil {
		return nil, err
	}
	res := api.ListMyConsentsResponse{Consents: make([]api.Consent, len(consents))}
	if nextPage != "" {
		res.NextPageToken = api.NewOptNilPageToken(api.PageToken(nextPage))
	}
	for i, consent := range consents {
		res.Consents[i] = consentResponse(consent)
	}
	return &api.ListMyConsentsResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     res,
	}, nil
}

// RevokeMyConsent revokes one of the signed-in person's consents and ends
// its client's refresh grants for them.
func (h *Handler) RevokeMyConsent(ctx context.Context, params api.RevokeMyConsentParams) (api.RevokeMyConsentRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.consentService.RevokeMine(ctx, service.RevokeMyConsentInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
		ConsentID: string(params.ConsentID),
	}); err != nil {
		return nil, err
	}
	return &api.RevokeMyConsentNoContent{}, nil
}

// RevokeMyConsents disconnects every app of the signed-in person at once:
// every consent, refresh grant and unredeemed code of theirs ends, a
// first-party client's included (ADR 082, amendment of 2026-12-03).
func (h *Handler) RevokeMyConsents(ctx context.Context, params api.RevokeMyConsentsParams) (api.RevokeMyConsentsRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.consentService.RevokeAllMine(ctx, service.RevokeAllMyConsentsInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
	}); err != nil {
		return nil, err
	}
	return &api.RevokeMyConsentsNoContent{}, nil
}

// RevokeUserConsents disconnects every app of another person at once, as
// RevokeMyConsents does for the signed-in one. It asks what setting their
// password asks: admin on the user's project and the cover check (ADR 094
// §4), since it ends what the person connected.
func (h *Handler) RevokeUserConsents(ctx context.Context, params api.RevokeUserConsentsParams) (api.RevokeUserConsentsRes, error) {
	// It only takes access away, so a platform admin's token may contain an
	// account with it: no own-session step (ADR 098 §3).
	projectID, err := h.requireResourceAccess(ctx, string(params.UserID), userAccess, opAdminWrite)
	if err != nil {
		return nil, err
	}
	if err := h.requireUserCover(ctx, userAccess, projectID, string(params.UserID)); err != nil {
		return nil, err
	}
	if err := h.consentService.RevokeAllOfUser(ctx, service.RevokeAllUserConsentsInput{
		ProjectID: projectID,
		UserID:    string(params.UserID),
	}); err != nil {
		return nil, err
	}
	return &api.RevokeUserConsentsNoContent{}, nil
}

func consentResponse(consent *domain.Consent) api.Consent {
	out := api.Consent{
		ID:             api.ConsentID(consent.ID),
		ClientID:       consent.ClientID,
		Scopes:         append([]string{}, consent.Scopes...),
		DeclinedScopes: append([]string{}, consent.Declined...),
		CreatedAt:      consent.CreatedAt,
		UpdatedAt:      consent.UpdatedAt,
		ExpiresAt:      consent.ExpiresAt,
	}
	if consent.Resource != "" {
		out.Resource = api.NewOptString(consent.Resource)
	}
	if consent.ClientName != "" {
		out.ClientName = api.NewOptString(consent.ClientName)
	}
	return out
}

func consentErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrConsentNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	default:
		return internalErrorResponse(err)
	}
}
