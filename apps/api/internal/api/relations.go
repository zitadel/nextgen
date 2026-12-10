package api

import (
	"context"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// relationAccess gates a project's own relations and authorization model
// (on-ramp.md §5). Relations are not in resource_scope_index; every op
// takes project_id from the query, as grants do.
var relationAccess = resourceAccess{
	readMiss:  domain.ErrRelationNotFound,
	writeMiss: domain.ErrRelationNotFound,
	denied:    domain.ErrRelationPermissionDenied,
}

// WithAuthorizationService wires the relation operations and the
// authorization model read; nil answers them not implemented.
func (h *Handler) WithAuthorizationService(s *service.AuthorizationService) *Handler {
	h.authorizationService = s
	return h
}

// WriteRelations implements writeRelations.
func (h *Handler) WriteRelations(ctx context.Context, req *api.WriteRelationsRequest, params api.WriteRelationsParams) (api.WriteRelationsRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, relationAccess, opWrite); err != nil {
		return nil, err
	}
	if h.authorizationService == nil {
		return nil, domain.ErrNotImplemented()
	}
	if err := h.authorizationService.WriteRelations(ctx, projectID, relationChanges(req.Writes), relationChanges(req.Deletes)); err != nil {
		return nil, err
	}
	return &api.WriteRelationsNoContent{}, nil
}

func relationChanges(items []api.Relation) []service.RelationChange {
	changes := make([]service.RelationChange, len(items))
	for i, item := range items {
		changes[i] = service.RelationChange{Object: item.Object, Relation: item.Relation, Subject: item.Subject}
	}
	return changes
}

// QueryRelations implements queryRelations.
func (h *Handler) QueryRelations(ctx context.Context, req *api.QueryRelationsRequest, params api.QueryRelationsParams) (api.QueryRelationsRes, error) {
	projectID := listProjectID(ctx, params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, relationAccess, opRead); err != nil {
		return nil, err
	}
	if h.authorizationService == nil {
		return nil, domain.ErrNotImplemented()
	}
	query := service.RelationQuery{
		Object:   req.Object.Value,
		Relation: req.Relation.Value,
		Subject:  req.Subject.Value,
		Limit:    int(req.Limit.Value),
	}
	if token, ok := req.PageToken.Get(); ok {
		query.PageToken = string(token)
	}
	page, err := h.authorizationService.QueryRelations(ctx, projectID, query)
	if err != nil {
		return nil, err
	}
	resp := &api.QueryRelationsResponse{Relations: make([]api.Relation, len(page.Items))}
	for i, tuple := range page.Items {
		resp.Relations[i] = api.Relation{Object: tuple.Object(), Relation: tuple.Relation, Subject: tuple.Subject()}
	}
	if page.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(page.NextPageToken))
	}
	return resp, nil
}

// CheckRelation implements checkRelation. The client's own secret
// authenticates it in the project, as for decisions.
func (h *Handler) CheckRelation(ctx context.Context, req *api.CheckRelationRequest) (api.CheckRelationRes, error) {
	if h.authorizationService == nil {
		return nil, domain.ErrNotImplemented()
	}
	client, err := clientBasicFromContext(ctx)
	if err != nil {
		return nil, err
	}
	allowed, err := h.authorizationService.CheckRelation(ctx, service.CheckRequest{
		ClientID:     client.clientID,
		ClientSecret: client.secret,
		ProjectID:    string(req.ProjectID.Value),
		Subject:      req.Subject.Value,
		Token:        req.Token.Value,
		Relation:     req.Relation,
		Object:       req.Object,
	})
	if err != nil {
		return nil, err
	}
	return &api.CheckRelationResponse{Allowed: allowed}, nil
}

// GetAuthorizationModel implements getAuthorizationModel.
func (h *Handler) GetAuthorizationModel(ctx context.Context, params api.GetAuthorizationModelParams) (api.GetAuthorizationModelRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, relationAccess, opRead); err != nil {
		return nil, err
	}
	if h.authorizationService == nil {
		return nil, domain.ErrNotImplemented()
	}
	live, revision, err := h.authorizationService.LiveRevision(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if revision == nil {
		return nil, domain.ErrAuthorizationModelNotFound()
	}
	return &api.AuthorizationModelResponse{
		ID:                 revision.ID,
		Model:              revision.Model,
		LoginConfigVersion: live.Release.ID,
	}, nil
}

func relationErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrRelationNotFound().Code, domain.ErrAuthorizationModelNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrRelationInvalid(domain.RelationInvalidDetails{}).Code, domain.ErrRelationCheckTooComplex().Code,
		domain.ErrAuthorizationModelInvalid(domain.AuthorizationModelInvalidDetails{}).Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrRelationPermissionDenied().Code, domain.ErrAuthorizationModelPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrRelationNoModel().Code, domain.ErrAuthorizationModelInUse(domain.AuthorizationModelInUseDetails{}).Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
