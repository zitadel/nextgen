package api

import (
	"context"
	"errors"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Handler) PublishApplication(ctx context.Context, req *api.CreateApplicationRequest, params api.PublishApplicationParams) (api.PublishApplicationRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), applicationAccess, opWrite); err != nil {
		return nil, err
	}
	document, err := req.Application.MarshalJSON()
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode application")
	}
	// The Login the application chooses is checked before anything is saved.
	chosen, chooses := req.Login.Get()
	if chooses || req.Origins != nil {
		if h.loginService == nil {
			return nil, domain.ErrInternal(errors.New("login service not configured"))
		}
		parsed, err := domain.ParseApplicationDocument(document)
		if err != nil {
			return nil, err
		}
		if err := h.loginService.CheckApplicationLogin(ctx, string(params.ProjectID), parsed.Slug, chosen, chooses); err != nil {
			return nil, err
		}
	}
	result, err := h.applicationService.CreateOrReviseRegistered(ctx, string(params.ProjectID), document, params.IdempotencyKey.Or(""))
	if err != nil {
		return nil, err
	}
	if chooses || req.Origins != nil {
		input := service.SetApplicationLoginInput{ProjectID: string(params.ProjectID), ApplicationID: result.Application.ID}
		if chooses {
			input.Login = &chosen
		}
		if req.Origins != nil {
			input.Origins = &req.Origins
		}
		if _, err := h.loginService.SetApplicationLogin(ctx, input); err != nil {
			return nil, err
		}
	}
	app, err := toAPIApplicationResponse(result.Application)
	if err != nil {
		return nil, err
	}
	resp := api.CreateApplicationResponse{
		ID:         app.ID,
		RevisionID: app.RevisionID,
		Slug:       app.Slug,
		Declared:   app.Declared,
		CreatedAt:  app.CreatedAt,
		UpdatedAt:  app.UpdatedAt,
		Definition: app.Definition,
	}
	for _, secret := range result.Secrets {
		resp.ClientSecrets = append(resp.ClientSecrets, api.ApplicationClientSecret{Client: secret.Slug, ClientID: secret.ClientID, Secret: secret.Secret})
	}
	if result.Created {
		return new(api.PublishApplicationCreated(resp)), nil
	}
	return new(api.PublishApplicationOK(resp)), nil
}

func (h *Handler) GetApplication(ctx context.Context, params api.GetApplicationParams) (api.GetApplicationRes, error) {
	projectID, err := h.requireResourceAccessInProject(ctx, string(params.ProjectID), params.ApplicationID, applicationAccess, opRead)
	if err != nil {
		return nil, err
	}
	entity, err := h.applicationService.Get(ctx, projectID, params.ApplicationID)
	if err != nil {
		return nil, err
	}
	resp, err := toAPIApplicationResponse(entity)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

// RotateApplicationClientSecret gives a client of a registered application a
// new secret. It is a write on the application, as publishing a revision is,
// so it asks what publishApplication asks: the editor relation on the
// project, which a retry of a publish already replaced a secret under.
func (h *Handler) RotateApplicationClientSecret(ctx context.Context, req *api.RotateClientSecretRequest, params api.RotateApplicationClientSecretParams) (api.RotateApplicationClientSecretRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, applicationAccess, opWrite); err != nil {
		return nil, err
	}
	result, err := h.applicationService.RotateClientSecret(ctx, service.RotateClientSecretInput{
		ProjectID:     projectID,
		ApplicationID: params.ApplicationID,
		Client:        req.Client,
		KeepPrevious:  req.PreviousSecrets == api.RotateClientSecretRequestPreviousSecretsKeepOneDay,
	})
	if err != nil {
		return nil, err
	}
	return &api.RotateClientSecretResponse{
		ClientSecret:         api.ApplicationClientSecret{Client: result.Secret.Slug, ClientID: result.Secret.ClientID, Secret: result.Secret.Secret},
		PreviousSecretsEndAt: result.PreviousSecretsEndAt,
	}, nil
}

func (h *Handler) QueryApplications(ctx context.Context, req *api.QueryApplicationsRequest, params api.QueryApplicationsParams) (api.QueryApplicationsRes, error) {
	ctx, _, err := h.requireProjectListAccess(ctx, string(params.ProjectID), applicationAccess, domain.ResourceKindApplication)
	if err != nil {
		return nil, err
	}
	input := service.ListApplicationsInput{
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
	result, err := h.applicationService.List(ctx, input)
	if err != nil {
		return nil, err
	}
	resp := &api.QueryApplicationsResponse{Applications: make([]api.ApplicationResponse, 0, len(result.Items))}
	for _, entity := range result.Items {
		application, err := toAPIApplicationResponse(entity)
		if err != nil {
			return nil, err
		}
		resp.Applications = append(resp.Applications, application)
	}
	if result.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(result.NextPageToken))
	}
	return resp, nil
}

func (h *Handler) GetApplicationRevision(ctx context.Context, params api.GetApplicationRevisionParams) (api.GetApplicationRevisionRes, error) {
	projectID := string(params.ProjectID)
	entity, err := h.applicationService.GetRevision(ctx, projectID, string(params.RevisionID))
	if err != nil {
		// A miss answers as a revision of an application outside the caller's
		// scope does, so an unknown id reads like a hidden one (#2112).
		if accessErr := h.requireTargetAccess(ctx, projectID, string(params.RevisionID), applicationAccess, opRead); accessErr != nil {
			return nil, accessErr
		}
		return nil, err
	}
	if _, err := h.requireResourceAccessInProject(ctx, projectID, entity.ID, applicationAccess, opRead); err != nil {
		return nil, err
	}
	resp, err := toAPIApplicationResponse(entity)
	if err != nil {
		return nil, err
	}
	return &resp, nil
}

func toAPIApplicationResponse(entity *domain.Application) (api.ApplicationResponse, error) {
	resp := api.ApplicationResponse{
		ID:         entity.ID,
		RevisionID: entity.RevisionID,
		Slug:       entity.Slug,
		Declared:   entity.IsDeclared,
		CreatedAt:  entity.CreatedAt,
		UpdatedAt:  entity.UpdatedAt,
	}
	if err := resp.Definition.UnmarshalJSON(entity.Document); err != nil {
		return api.ApplicationResponse{}, domain.ErrInternal(err).WithMessage("failed to decode stored application")
	}
	return resp, nil
}

func applicationErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrApplicationNotFound().Code, domain.ErrApplicationClientNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrApplicationClientSecretInvalid().Code:
		return errorResponseWithStatusCode(http.StatusUnauthorized, err)
	case domain.ErrApplicationFieldImmutable(nil).Code, domain.ErrApplicationInvalid(nil, nil).Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrApplicationPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrApplicationIdempotencyKeyReused().Code:
		return errorResponseWithStatusCode(http.StatusUnprocessableEntity, err)
	case domain.ErrApplicationClientIDTaken().Code, domain.ErrApplicationRevisionConflict().Code,
		domain.ErrApplicationDeclared().Code, domain.ErrApplicationRegistered().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
