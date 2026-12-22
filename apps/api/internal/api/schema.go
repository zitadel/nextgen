package api

import (
	"context"
	"errors"
	"net/http"
	"slices"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Handler) PublishSchema(ctx context.Context, req api.PublishSchemaReq, params api.PublishSchemaParams) (api.PublishSchemaRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), schemaAccess, opWrite); err != nil {
		return nil, err
	}
	var schema *domain.JSONSchema

	switch req.Type {
	case api.UserSchemaPublishSchemaReq:
		schemabs, err := req.UserSchema.MarshalJSON()
		if err != nil {
			return nil, err
		}
		schema, err = h.schemaService.CreateSchema(ctx,
			service.CreateSchemaInput{
				ProjectID: string(params.ProjectID),
				TeamID:    string(params.TeamID.Value),
				Schema:    schemabs,
			})
		if err != nil {
			return nil, err
		}
		return domainSchemaToApiSchema(schema)
	case api.SchemaURLPublishSchemaReq:
		schema, err := h.schemaService.CreateSchemaByUrl(ctx,
			service.CreateSchemaByURLInput{
				ProjectID: string(params.ProjectID),
				TeamID:    string(params.TeamID.Value),
				URL:       req.SchemaURL.URL,
			})
		if err != nil {
			return nil, err
		}
		return domainSchemaToApiSchema(schema)
	default:
		return nil, unknownSchemaKindError
	}
}

func (h *Handler) GetSchema(ctx context.Context, params api.GetSchemaParams) (api.GetSchemaRes, error) {
	projectID, err := h.requireResourceAccessInProject(ctx, string(params.ProjectID), params.SchemaID, schemaAccess, opRead)
	if err != nil {
		return nil, err
	}
	schema, err := h.schemaService.GetSchema(ctx, projectID, params.SchemaID)
	if err != nil {
		return nil, err
	}

	apiSchema, err := domainSchemaToApiSchema(schema)
	if err != nil {
		return nil, err
	}
	return apiSchema, nil
}

func (h *Handler) GetSchemaRevision(ctx context.Context, params api.GetSchemaRevisionParams) (api.GetSchemaRevisionRes, error) {
	projectID := string(params.ProjectID)
	schema, err := h.schemaService.GetSchemaRevision(ctx, projectID, params.RevisionID)
	if err != nil {
		// A miss answers as a revision outside the caller's scope does.
		if accessErr := h.requireTargetAccess(ctx, projectID, params.RevisionID, schemaAccess, opRead); accessErr != nil {
			return nil, accessErr
		}
		return nil, err
	}
	if _, err := h.requireResourceAccessInProject(ctx, projectID, schema.ID, schemaAccess, opRead); err != nil {
		return nil, err
	}
	return domainSchemaToApiSchema(schema)
}

func (h *Handler) ListSchemaRevisions(ctx context.Context, params api.ListSchemaRevisionsParams) (api.ListSchemaRevisionsRes, error) {
	projectID, err := h.requireResourceAccessInProject(ctx, string(params.ProjectID), params.SchemaID, schemaAccess, opRead)
	if err != nil {
		return nil, err
	}
	includeInUse := slices.Contains(params.Expand, api.SchemaExpandInUse)
	if includeInUse {
		if err := h.requireProjectAccess(ctx, projectID, schemaAccess, opRead); err != nil {
			return nil, domain.ErrJSONSchemaPermissionDenied().
				WithMessage("expanding a schema's in_use flag requires read on the whole project")
		}
		if err := h.requireInUseExpand(ctx); err != nil {
			return nil, err
		}
	}
	// Every row is a revision of the schema the check above allowed.
	ctx = service.WithAuthzListSkipOnce(ctx)
	listed, err := h.schemaService.ListSchemaRevisions(ctx, service.ListSchemaRevisionsInput{
		ProjectID:    projectID,
		ID:           params.SchemaID,
		IncludeInUse: includeInUse,
		PageToken:    string(params.PageToken.Or("")),
		Limit:        int(params.Limit.Or(0)),
	})
	if err != nil {
		return nil, err
	}
	resp := &api.ListSchemaRevisionsResponse{Revisions: make([]api.Schema, len(listed.Items))}
	for i, schema := range listed.Items {
		apiSchema, err := domainSchemaToApiSchema(schema)
		if err != nil {
			return nil, err
		}
		resp.Revisions[i] = *apiSchema
	}
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return resp, nil
}

func (h *Handler) ListSchemas(ctx context.Context, params api.ListSchemasParams) (api.ListSchemasRes, error) {
	ctx, projectWide, err := h.requireProjectListAccess(ctx, string(params.ProjectID), schemaAccess, domain.ResourceKindSchema)
	if err != nil {
		return nil, err
	}

	// in_use asks whether any user of the project is on a revision, without the
	// list authz predicate, so it is only answered to a caller that reads every
	// user: read on the whole project, plus user.read for a token.
	includeInUse := slices.Contains(params.Expand, api.SchemaExpandInUse)
	if includeInUse {
		if !projectWide {
			return nil, domain.ErrJSONSchemaPermissionDenied().
				WithMessage("expanding a schema's in_use flag requires read on the whole project")
		}
		if err := h.requireInUseExpand(ctx); err != nil {
			return nil, err
		}
	}

	// The wire enum and the domain enum carry the same values, but the mapping
	// is explicit so an added kind cannot silently pass through unrecognised.
	var kind *domain.JSONSchemaKind
	if params.Kind.Set {
		parsed, err := domain.JSONSchemaKindString(string(params.Kind.Value))
		if err != nil {
			return nil, err
		}
		kind = &parsed
	}

	var objectTypes []string
	if objectType, ok := params.ObjectType.Get(); ok {
		objectTypes = []string{objectType}
	}
	schemas, err := h.schemaService.ListSchemas(ctx, service.ListSchemasInput{
		ProjectID:    string(params.ProjectID),
		ObjectTypes:  objectTypes,
		Kind:         kind,
		IncludeInUse: includeInUse,
		PageToken:    string(params.PageToken.Value),
		Limit:        int(params.Limit.Value),
	})
	if err != nil {
		return nil, err
	}

	resp := api.ListSchemasResponse{Schemas: make([]api.Schema, len(schemas.Items))}
	for i, schema := range schemas.Items {
		apiSchema, err := domainSchemaToApiSchema(schema)
		if err != nil {
			return nil, err
		}
		resp.Schemas[i] = *apiSchema
	}
	if schemas.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(schemas.NextPageToken))
	}

	return &resp, nil
}

// requireInUseExpand admits the in_use expand: it reads every user, so a token
// needs user.read too.
func (h *Handler) requireInUseExpand(ctx context.Context) error {
	if err := requireExpandCeiling(ctx, "schema-expand", string(api.SchemaExpandInUse)); err != nil {
		return err
	}
	scopeCtx, _ := GetScopeContext(ctx)
	if scopeCtx.PrincipalType != domain.AuthzPrincipalTypeUser {
		return requireExpandScope(ctx, "user.read", domain.ErrJSONSchemaPermissionDenied,
			"expanding a schema's in_use flag requires user.read")
	}
	return nil
}

// domainSchemaToApiSchema wraps the stored customer-authored document in the
// server-owned envelope; every schema read goes through it.
func domainSchemaToApiSchema(schema *domain.JSONSchema) (*api.Schema, error) {
	document := api.UserSchema{}
	if err := document.UnmarshalJSON(schema.Schema); err != nil {
		return nil, err
	}

	metadata := api.SchemaMetadata{CreatedAt: schema.CreatedAt}
	if schema.InUse != nil {
		metadata.InUse = api.NewOptBool(*schema.InUse)
	}
	return &api.Schema{
		ID:         schema.ID,
		RevisionID: schema.RevisionID,
		Schema:     api.NewUserSchemaSchemaDocument(document),
		Metadata:   metadata,
	}, nil
}

// ------------------ Errors ---------------

func schemaErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrJSONSchemaNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrJSONSchemaAlreadyExists().Code,
		domain.ErrJSONSchemaRevisionConflict().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrJSONSchemaInvalid().Code,
		domain.ErrJSONSchemaFetchDenied().Code,
		domain.ErrJSONSchemaFetchTooLarge().Code,
		domain.ErrJSONSchemaFetchTooManyRedirects().Code,
		domain.ErrJSONSchemaFetchDowngrade().Code,
		domain.ErrJSONSchemaFetchTimeout().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrJSONSchemaPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	default:
		return internalErrorResponse(err)
	}
}

var unknownSchemaKindError = errors.New("unknown kind of schema")
