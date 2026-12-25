package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/service"
)

// idpEndpointsPartialCode is read once: building a domain.Error captures its
// origin.
var idpEndpointsPartialCode = domain.ErrIDPEndpointsPartial(nil).Code

func (h *Handler) PublishConnection(ctx context.Context, req *api.PublishConnectionRequest, params api.PublishConnectionParams) (api.PublishConnectionRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), idpAccess, opWrite); err != nil {
		return nil, err
	}
	// The stored document is the decoded request written back out, so the
	// defaults the decoder filled in are part of the revision.
	document, err := req.Connection.MarshalJSON()
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode identity provider connection")
	}
	result, err := h.idpConnectionService.CreateOrRevise(ctx, string(params.ProjectID), document, connectionTrustCheck(string(params.ProjectID), idpAccess))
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
		created := api.PublishConnectionCreated(resp)
		return &created, nil
	}
	revised := api.PublishConnectionOK(resp)
	return &revised, nil
}

// connectionTrustCheck asks admin on the project for a write that changes
// whose word a connection takes for who a person is (ADR 094 §4): the gate
// before it asked editor, which writes the rest of a connection. res is what
// the operation refuses as: a connection, or a release.
func connectionTrustCheck(projectID string, res resourceAccess) service.ConnectionTrustCheck {
	return func(ctx context.Context, stmts service.AuthzResolverStatements, slug string) error {
		err := requireProjectAccess(ctx, stmts, projectID, res, opAdminWrite)
		if denied := res.denied(); errors.Is(err, denied) {
			return denied.WithMessage(fmt.Sprintf(
				"connection %q: the admin role on the project is needed to name or change its endpoints, to change its client, or to set, change or drop its `id_jag` block", slug))
		}
		return err
	}
}

// Connection reads resolve the path id through the resource scope index in
// the named project, so a grant scoped to one connection reaches that
// connection, its revision list and each of its revisions. A revision has no
// index row of its own: its read resolves the connection it belongs to and
// checks the grant on that.

func (h *Handler) GetConnection(ctx context.Context, params api.GetConnectionParams) (api.GetConnectionRes, error) {
	projectID, err := h.requireResourceAccessInProject(ctx, string(params.ProjectID), params.ConnectionID, idpAccess, opRead)
	if err != nil {
		return nil, err
	}
	entity, err := h.idpConnectionService.Get(ctx, projectID, params.ConnectionID)
	if err != nil {
		return nil, err
	}
	resp, err := toAPIIdpResponse(entity)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

func (h *Handler) GetConnectionRevision(ctx context.Context, params api.GetConnectionRevisionParams) (api.GetConnectionRevisionRes, error) {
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

func (h *Handler) ListConnectionRevisions(ctx context.Context, params api.ListConnectionRevisionsParams) (api.ListConnectionRevisionsRes, error) {
	projectID, err := h.requireResourceAccessInProject(ctx, string(params.ProjectID), params.ConnectionID, idpAccess, opRead)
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
		ID:        params.ConnectionID,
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
	resp := &api.ListConnectionRevisionsResponse{Revisions: revisions}
	if result.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(result.NextPageToken))
	}
	return resp, nil
}

func (h *Handler) QueryConnections(ctx context.Context, req *api.QueryConnectionsRequest, params api.QueryConnectionsParams) (api.QueryConnectionsRes, error) {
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
	resp := &api.QueryConnectionsResponse{Connections: idps}
	if result.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(result.NextPageToken))
	}
	return resp, nil
}

/* ---------------- CONVERTERS ---------------- */

func toAPIIdpResponse(entity *domain.IDPConnection) (api.ConnectionResponse, error) {
	resp := api.ConnectionResponse{
		ID:         entity.ID,
		RevisionID: entity.RevisionID,
		Slug:       entity.Slug,
		CreatedAt:  entity.CreatedAt,
		UpdatedAt:  entity.UpdatedAt,
	}
	if err := resp.Definition.UnmarshalJSON(entity.Document); err != nil {
		return api.ConnectionResponse{}, domain.ErrInternal(err).WithMessage("failed to decode stored identity provider connection")
	}
	return resp, nil
}

func toAPIIdpResponses(entities []*domain.IDPConnection) ([]api.ConnectionResponse, error) {
	out := make([]api.ConnectionResponse, 0, len(entities))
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
