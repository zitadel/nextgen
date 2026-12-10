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
	case domain.ErrDelegationInvalid().Code, domain.ErrDelegationSubjectInvalid().Code,
		domain.ErrDelegationOtherApplication().Code, domain.ErrDelegationScopeNotHeld().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrDelegationPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrDelegationNotActive().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

// ListDelegations lists a project's delegations to its admins: who acts for
// whom is the project's record of authority (agent-authority contracts §2),
// so a viewer or an editor is refused.
func (h *Handler) ListDelegations(ctx context.Context, req *api.QueryDelegationsRequest, params api.ListDelegationsParams) (api.ListDelegationsRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, delegationAccess, opAdminRead); err != nil {
		return nil, err
	}
	filter, err := delegationFilter(projectID, req.Filter)
	if err != nil {
		return nil, err
	}
	delegations, next, err := h.delegationService.List(ctx, service.ListDelegationsInput{
		Filter:    filter,
		Limit:     int(req.Limit.Or(0)),
		PageToken: string(req.PageToken.Or("")),
	})
	if err != nil {
		return nil, err
	}
	now := time.Now()
	resp := &api.QueryDelegationsResponse{Delegations: make([]api.Delegation, 0, len(delegations))}
	for _, delegation := range delegations {
		resp.Delegations = append(resp.Delegations, delegationToAPI(delegation, now))
	}
	if next != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(next))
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

// RevokeDelegation ends a delegation, the delegations its chain leads to and
// the tokens issued under them, for the project's admins.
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

// delegationFilter reads a query's filters into the storage filter: each
// field once, with equals.
func delegationFilter(projectID string, items []api.QueryDelegationsRequestFilterItem) (domain.DelegationFilter, error) {
	filter := domain.DelegationFilter{ProjectID: projectID}
	seen := make(map[api.DelegationFilterField]bool, len(items))
	for _, item := range items {
		if item.Operation != api.FilterOperationEquals {
			return filter, domain.ErrDelegationInvalid().WithMessage("filter " + string(item.Field) + " supports equals only")
		}
		if seen[item.Field] {
			return filter, domain.ErrDelegationInvalid().WithMessage("filter " + string(item.Field) + " is given twice")
		}
		seen[item.Field] = true
		value := filterValue(item.Value)
		if item.Field == api.DelegationFilterFieldActive {
			active, ok := value.(bool)
			if !ok {
				return filter, domain.ErrDelegationInvalid().WithMessage("filter active takes true or false")
			}
			filter.Active = &active
			continue
		}
		text, ok := value.(string)
		if !ok || text == "" {
			return filter, domain.ErrDelegationInvalid().WithMessage("filter " + string(item.Field) + " takes a non-empty string")
		}
		switch item.Field {
		case api.DelegationFilterFieldUserID:
			filter.UserID = text
		case api.DelegationFilterFieldClientID:
			filter.ClientID = text
		case api.DelegationFilterFieldResource:
			filter.Resource = text
		case api.DelegationFilterFieldType:
			if !domain.DelegationType(text).Valid() {
				return filter, domain.ErrDelegationInvalid().WithMessage("filter type takes consent or exchange")
			}
			filter.Type = domain.DelegationType(text)
		default:
			return filter, domain.ErrDelegationInvalid().WithMessage("filter " + string(item.Field) + " is not one delegations are filtered by")
		}
	}
	return filter, nil
}

// delegationToAPI answers a delegation, active as of now.
func delegationToAPI(d *domain.Delegation, now time.Time) api.Delegation {
	resp := api.Delegation{
		ID:        api.DelegationID(d.ID),
		ProjectID: d.ProjectID,
		Type:      api.DelegationType(d.Type),
		UserID:    d.UserID,
		ClientID:  d.ClientID,
		Grantor:   d.Grantor,
		Scopes:    slices.Clone(d.Scopes),
		CreatedAt: d.CreatedAt,
		ExpiresAt: d.ExpiresAt,
		Active:    d.Active(now),
	}
	if resp.Scopes == nil {
		resp.Scopes = []string{}
	}
	if d.ParentID != "" {
		resp.ParentID = api.NewOptNilDelegationID(api.DelegationID(d.ParentID))
	}
	if d.Resource != "" {
		resp.Resource = api.NewOptNilString(d.Resource)
	}
	if d.Issuer != "" {
		resp.Issuer = api.NewOptNilString(d.Issuer)
	}
	if d.SessionID != "" {
		resp.SessionID = api.NewOptNilString(d.SessionID)
	}
	if d.RevokedAt != nil {
		resp.RevokedAt = api.NewOptNilDateTime(*d.RevokedAt)
		resp.RevokedReason = api.NewOptNilString(d.RevokedReason)
	}
	return resp
}
