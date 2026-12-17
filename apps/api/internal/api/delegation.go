package api

import (
	"context"
	"net/http"
	"slices"
	"time"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// delegationErrorResponse maps the dlg.* errors to their statuses.
func delegationErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrDelegationNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrDelegationInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrDelegationPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	default:
		return internalErrorResponse(err)
	}
}

// QueryDelegations lists a project's delegations to its admins: who acts
// for whom is the project's record of authority, so a viewer or an editor is
// refused.
func (h *Handler) QueryDelegations(ctx context.Context, req *api.QueryDelegationsRequest, params api.QueryDelegationsParams) (api.QueryDelegationsRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, delegationAccess, opAdminRead); err != nil {
		return nil, err
	}
	svcReq := service.QueryDelegationsRequest{
		ProjectID: projectID,
		Limit:     int(req.Limit.Or(0)),
		PageToken: string(req.PageToken.Or("")),
	}
	if sorting, ok := req.Sorting.Get(); ok {
		svcReq.Sorting = sortingToService(sorting.Field, sorting.Direction)
	}
	for _, filter := range req.Filter {
		svcReq.Filters = append(svcReq.Filters, filterToService(filter.Field, filter.Operation, filter.Value))
	}
	listed, err := h.delegationService.Query(ctx, svcReq)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	resp := &api.QueryDelegationsResponse{Delegations: make([]api.Delegation, 0, len(listed.Delegations))}
	for _, delegation := range listed.Delegations {
		resp.Delegations = append(resp.Delegations, delegationToAPI(delegation, now))
	}
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return resp, nil
}

// GetDelegation reads one of a project's delegations, for its admins.
func (h *Handler) GetDelegation(ctx context.Context, params api.GetDelegationParams) (api.GetDelegationRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, delegationAccess, opAdminRead); err != nil {
		return nil, err
	}
	delegation, err := h.delegationService.Get(ctx, projectID, string(params.DelegationID))
	if err != nil {
		return nil, err
	}
	resp := delegationToAPI(delegation, time.Now())
	return &resp, nil
}

// RevokeDelegation ends a delegation and the token issued under it, for the
// project's admins.
func (h *Handler) RevokeDelegation(ctx context.Context, params api.RevokeDelegationParams) (api.RevokeDelegationRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, delegationAccess, opDelete); err != nil {
		return nil, err
	}
	delegation, err := h.delegationService.Revoke(ctx, projectID, string(params.DelegationID))
	if err != nil {
		return nil, err
	}
	resp := delegationToAPI(delegation, time.Now())
	return &resp, nil
}

// delegationToAPI answers a delegation, active as of now.
func delegationToAPI(d *domain.Delegation, now time.Time) api.Delegation {
	resp := api.Delegation{
		ID:           api.DelegationID(d.ID),
		ProjectID:    d.ProjectID,
		Type:         api.DelegationType(d.Type),
		UserID:       d.UserID,
		ClientID:     d.ClientID,
		Grantor:      d.Grantor,
		ConnectionID: d.IDPConnectionID,
		Scopes:       slices.Clone(d.Scopes),
		CreatedAt:    d.CreatedAt,
		ExpiresAt:    d.ExpiresAt,
		Active:       d.Active(now),
	}
	if resp.Scopes == nil {
		resp.Scopes = []string{}
	}
	if d.Resource != "" {
		resp.Resource = api.NewOptNilString(d.Resource)
	}
	if d.Issuer != "" {
		resp.Issuer = api.NewOptNilString(d.Issuer)
	}
	if d.RevokedAt != nil {
		resp.RevokedAt = api.NewOptNilDateTime(*d.RevokedAt)
		resp.RevokedReason = api.NewOptNilString(d.RevokedReason)
	}
	return resp
}
