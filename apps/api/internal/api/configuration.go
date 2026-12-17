package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/service"
)

// GetConfiguration answers what the project's primary origins serve. It reads
// a release and the deployment that made it live, so it asks for both reads.
func (h *Handler) GetConfiguration(ctx context.Context, params api.GetConfigurationParams) (api.GetConfigurationRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, releaseAccess, opRead); err != nil {
		return nil, err
	}
	if err := h.requireProjectAccess(ctx, projectID, deploymentAccess, opRead); err != nil {
		return nil, err
	}
	live, err := h.configurationService.Get(ctx, projectID)
	if err != nil {
		return nil, err
	}
	resp := &api.Configuration{Resources: []api.ServedResource{}, Origins: []api.Origin{}}
	if live.Release == nil || live.Deployment == nil {
		resp.Revision.SetToNull()
		resp.AppliedAt.SetToNull()
		resp.Message.SetToNull()
		resp.GitSha.SetToNull()
		return resp, nil
	}
	resp.Revision = api.NewNilReleaseContentHash(toAPIReleaseContentHash(live.Release.ContentHash))
	resp.AppliedAt = api.NewNilDateTime(live.Deployment.DeployedAt)
	if message := live.Deployment.Metadata.Message; message != nil {
		resp.Message = api.NewNilString(*message)
	} else {
		resp.Message.SetToNull()
	}
	if sha := live.Release.Metadata.GitSHA; sha != nil {
		resp.GitSha = api.NewNilString(*sha)
		resp.GitDirty = live.Release.Metadata.GitDirty
	} else {
		resp.GitSha.SetToNull()
	}
	resp.Resources = make([]api.ServedResource, len(live.Release.Pointers))
	for i, pointer := range live.Release.Pointers {
		resp.Resources[i] = api.ServedResource{
			Kind:       api.ReleasePointerKind(pointer.Kind.String()),
			Handle:     pointer.Handle,
			RevisionID: pointer.RevisionID,
		}
	}
	slices.SortFunc(resp.Resources, func(a, b api.ServedResource) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Handle, b.Handle))
	})
	origins := live.Deployment.Origins()
	slices.Sort(origins)
	resp.Origins = make([]api.Origin, len(origins))
	for i, origin := range origins {
		resp.Origins[i] = api.Origin(origin)
	}
	return resp, nil
}

// SetConfiguration builds the bundle and makes it what the project's
// primary origins serve, in one transaction. It writes a release and a
// deployment inside, so it asks for what both ask for.
func (h *Handler) SetConfiguration(ctx context.Context, req *api.SetConfigurationRequest, params api.SetConfigurationParams) (api.SetConfigurationRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, releaseAccess, opWrite); err != nil {
		return nil, err
	}
	if err := h.requireProjectAccess(ctx, projectID, deploymentAccess, opWrite); err != nil {
		return nil, err
	}
	if err := requireBuildKindScopes(ctx, req.Bundle); err != nil {
		return nil, err
	}
	bundle, err := mapConfigurationBundle(projectID, req)
	if err != nil {
		return nil, err
	}
	input := service.ApplyConfigurationInput{
		Bundle: bundle,
		DryRun: req.DryRun.Or(false),
	}
	if req.ExpectedRevision.Set {
		input.Expected.Set = true
		if !req.ExpectedRevision.Null {
			input.Expected.Revision = new(fromAPIReleaseContentHash(req.ExpectedRevision.Value))
		}
	}

	output, err := h.configurationService.Apply(ctx, input)
	if err != nil {
		if bundleErr, ok := errors.AsType[*service.BundleValidationError](err); ok {
			return bundleValidationBadRequest(ctx, bundleErr), nil
		}
		if resp, ok := setConfigurationVariablesBadRequest(ctx, err); ok {
			return resp, nil
		}
		if resp, ok := configurationConflictResponse(ctx, err); ok {
			return resp, nil
		}
		return nil, err
	}

	resp := &api.SetConfigurationResult{
		Changed: output.Changed,
		DryRun:  output.DryRun,
		Changes: make([]api.ConfigurationChange, len(output.Changes)),
		Origins: make([]api.Origin, len(output.Origins)),
	}
	for i, origin := range output.Origins {
		resp.Origins[i] = api.Origin(origin)
	}
	if output.Revision != nil {
		resp.Revision = api.NewNilReleaseContentHash(toAPIReleaseContentHash(*output.Revision))
	} else {
		resp.Revision.SetToNull()
	}
	if output.Previous != nil {
		resp.PreviousRevision = api.NewNilReleaseContentHash(toAPIReleaseContentHash(*output.Previous))
	} else {
		resp.PreviousRevision.SetToNull()
	}
	for i, change := range output.Changes {
		resp.Changes[i] = api.ConfigurationChange{
			Kind:   api.ReleasePointerKind(change.Kind.String()),
			Handle: change.Handle,
			Change: api.ConfigurationChangeChange(change.Change),
		}
	}
	return resp, nil
}

// fromAPIReleaseContentHash is the digest as a release stores it, without the
// algorithm the wire names.
func fromAPIReleaseContentHash(hash api.ReleaseContentHash) string {
	return strings.TrimPrefix(string(hash), releaseContentHashWirePrefix)
}

// setConfigurationVariablesBadRequest answers dep.variables_missing and
// dep.variables_not_secret with details.kind and details.names on the body.
// Through NewError they would nest under details.details.
func setConfigurationVariablesBadRequest(ctx context.Context, err error) (*api.SetConfigurationBadRequest, bool) {
	de, ok := errors.AsType[domain.Error](err)
	if !ok {
		return nil, false
	}
	details, ok := de.Details.(domain.DeploymentVariablesDetails)
	if !ok {
		return nil, false
	}
	errlog.Log(ctx, err)
	return &api.SetConfigurationBadRequest{
		Code:    api.ErrorCode(de.Code),
		Message: de.Message,
		Details: api.NewOptSetConfigurationBadRequestDetails(api.SetConfigurationBadRequestDetails{
			Kind:  api.NewOptSetConfigurationBadRequestDetailsKind(api.SetConfigurationBadRequestDetailsKind(details.Kind)),
			Names: details.Names,
		}),
	}, true
}

// configurationConflictResponse answers cfg.conflict with the revision the
// project serves at the top of details.
func configurationConflictResponse(ctx context.Context, err error) (*api.ConfigurationConflict, bool) {
	de, ok := errors.AsType[domain.Error](err)
	if !ok {
		return nil, false
	}
	details, ok := de.Details.(domain.ConfigurationConflictDetails)
	if !ok {
		return nil, false
	}
	errlog.Log(ctx, err)
	var revision api.OptNilReleaseContentHash
	if details.Revision != nil {
		revision = api.NewOptNilReleaseContentHash(toAPIReleaseContentHash(*details.Revision))
	} else {
		revision.SetToNull()
	}
	return &api.ConfigurationConflict{
		Code:    api.ErrorCode(de.Code),
		Message: de.Message,
		Details: api.NewOptConfigurationConflictDetails(api.ConfigurationConflictDetails{Revision: revision}),
	}, true
}

// configurationErrorResponse maps the configuration error codes onto
// statuses.
func configurationErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrConfigurationConflict(domain.ConfigurationConflictDetails{}).Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
