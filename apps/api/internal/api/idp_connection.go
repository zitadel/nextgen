package api

import (
	"context"
	"errors"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/service"
)

// idpEndpointsPartialCode is read once: building a domain.Error captures its
// origin.
var idpEndpointsPartialCode = domain.ErrIDPEndpointsPartial(nil).Code

func (h *Handler) PublishIdp(ctx context.Context, req *api.CreateIdpRequest, params api.PublishIdpParams) (api.PublishIdpRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), idpAccess, opWrite); err != nil {
		return nil, err
	}
	// The stored document is the decoded request written back out, so the
	// defaults the decoder filled in are part of the revision.
	document, err := req.Idp.MarshalJSON()
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode identity provider connection")
	}
	if output, ok, err := h.integritySave(ctx, service.BuildReleaseInput{
		ProjectID: string(params.ProjectID),
		IDPs:      []service.BuildIDP{{Document: document}},
	}, params.ExpectedVersion); ok || err != nil {
		if err != nil {
			return nil, err
		}
		for _, saved := range output.Content.IDPConnections {
			if saved.Slug == string(req.Idp.Slug) {
				resp, err := toAPIIdpResponse(saved)
				if err != nil {
					return nil, err
				}
				revised := api.PublishIdpOK(resp)
				return &revised, nil
			}
		}
		return nil, domain.ErrInternal(nil).WithMessage("the saved identity provider connection is not live")
	}
	result, err := h.idpConnectionService.CreateOrRevise(ctx, string(params.ProjectID), document)
	if de, ok := errors.AsType[domain.Error](err); ok && de.Code == idpEndpointsPartialCode {
		// The engine refuses this at sign-in too, where it is the server's
		// fault. Only here is it the author's, so only here is it a 400.
		errlog.Log(ctx, de)
		refused := domainErrorDetails(de)
		return &refused, nil
	}
	if err != nil {
		return nil, err
	}
	resp, err := toAPIIdpResponse(result.Connection)
	if err != nil {
		return nil, err
	}
	if result.Created {
		created := api.PublishIdpCreated(resp)
		return &created, nil
	}
	revised := api.PublishIdpOK(resp)
	return &revised, nil
}

// Connection reads resolve the path id through the resource scope index in
// the named project, so a grant scoped to one connection reaches that
// connection, its revision list and each of its revisions. A revision has no
// index row of its own: its read resolves the connection it belongs to and
// checks the grant on that.

func (h *Handler) GetIdp(ctx context.Context, params api.GetIdpParams) (api.GetIdpRes, error) {
	projectID, err := h.requireResourceAccessInProject(ctx, string(params.ProjectID), params.IdpID, idpAccess, opRead)
	if err != nil {
		return nil, err
	}
	entity, err := h.idpConnectionService.Get(ctx, projectID, params.IdpID)
	if err != nil {
		return nil, err
	}
	resp, err := toAPIIdpResponse(entity)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

func (h *Handler) GetIdpRevision(ctx context.Context, params api.GetIdpRevisionParams) (api.GetIdpRevisionRes, error) {
	projectID := string(params.ProjectID)
	entity, err := h.idpConnectionService.GetRevision(ctx, projectID, params.RevisionID)
	if err != nil {
		// A miss answers as a revision of a connection outside the caller's
		// scope does: checked against the revision id as the target, so a
		// caller whose grants cover other connections cannot tell an unknown
		// id from a hidden one (#2112).
		if accessErr := h.requireTargetAccess(ctx, projectID, params.RevisionID, idpAccess, opRead); accessErr != nil {
			return nil, accessErr
		}
		return nil, err
	}
	if _, err := h.requireResourceAccessInProject(ctx, projectID, entity.ID, idpAccess, opRead); err != nil {
		return nil, err
	}
	resp, err := toAPIIdpResponse(entity)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

func (h *Handler) ListIdpRevisions(ctx context.Context, params api.ListIdpRevisionsParams) (api.ListIdpRevisionsRes, error) {
	projectID, err := h.requireResourceAccessInProject(ctx, string(params.ProjectID), params.IdpID, idpAccess, opRead)
	if err != nil {
		return nil, err
	}
	// The revisions are a list statement, which fails closed without list
	// authz on the context. The check above allowed the caller on this very
	// connection, and every row of the list is one of its revisions, so the
	// list needs no filter and takes the one-shot skip.
	ctx = service.WithAuthzListSkipOnce(ctx)
	result, err := h.idpConnectionService.ListRevisions(ctx, service.ListIDPConnectionRevisionsInput{
		ProjectID: projectID,
		ID:        params.IdpID,
		Limit:     int(params.Limit.Or(0)),
		PageToken: string(params.PageToken.Or("")),
	})
	if err != nil {
		return nil, err
	}
	revisions, err := toAPIIdpResponses(result.Items)
	if err != nil {
		return nil, err
	}
	resp := &api.ListIdpRevisionsResponse{Revisions: revisions}
	if result.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(result.NextPageToken))
	}
	return resp, nil
}

func (h *Handler) QueryIdps(ctx context.Context, req *api.QueryIdpsRequest, params api.QueryIdpsParams) (api.QueryIdpsRes, error) {
	ctx, _, err := h.requireProjectListAccess(ctx, string(params.ProjectID), idpAccess, domain.ResourceKindIDPConnection)
	if err != nil {
		return nil, err
	}
	input := service.ListIDPConnectionsInput{
		ProjectID: string(params.ProjectID),
		Limit:     int(req.Limit.Or(0)),
		PageToken: string(req.PageToken.Or("")),
	}
	if sorting, ok := req.Sorting.Get(); ok {
		input.Sorting = sortingToService(sorting.Field, sorting.Direction)
	}
	for _, filter := range req.Filter {
		input.Filters = append(input.Filters, filterToService(filter.Field, filter.Operation, filter.Value))
	}
	result, err := h.idpConnectionService.List(ctx, input)
	if err != nil {
		return nil, err
	}
	idps, err := toAPIIdpResponses(result.Items)
	if err != nil {
		return nil, err
	}
	resp := &api.QueryIdpsResponse{Idps: idps}
	if result.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(result.NextPageToken))
	}
	return resp, nil
}

/* ---------------- CONVERTERS ---------------- */

func toAPIIdpResponse(entity *domain.IDPConnection) (api.IdpResponse, error) {
	resp := api.IdpResponse{
		ID:         entity.ID,
		RevisionID: entity.RevisionID,
		Slug:       entity.Slug,
		CreatedAt:  entity.CreatedAt,
		UpdatedAt:  entity.UpdatedAt,
	}
	if err := resp.Definition.UnmarshalJSON(entity.Document); err != nil {
		return api.IdpResponse{}, domain.ErrInternal(err).WithMessage("failed to decode stored identity provider connection")
	}
	return resp, nil
}

func toAPIIdpResponses(entities []*domain.IDPConnection) ([]api.IdpResponse, error) {
	out := make([]api.IdpResponse, 0, len(entities))
	for _, entity := range entities {
		resp, err := toAPIIdpResponse(entity)
		if err != nil {
			return nil, err
		}
		out = append(out, resp)
	}
	return out, nil
}

// idpErrorResponse maps the IdP connection error codes onto statuses.
func idpErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrIDPConnectionNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrIDPConnectionFieldImmutable(nil).Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrIDPConnectionPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrIDPConnectionRevisionConflict().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrIDPIssuerTaken().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
