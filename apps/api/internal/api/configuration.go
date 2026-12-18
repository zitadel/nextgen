package api

import (
	"cmp"
	"context"
	"slices"

	api "github.com/zitadel/nextgen/internal/api/generated"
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
		resp.Version.SetToNull()
		resp.AppliedAt.SetToNull()
		resp.Message.SetToNull()
		resp.GitSha.SetToNull()
		return resp, nil
	}
	resp.Version = api.NewNilString(live.Deployment.ID)
	resp.AppliedAt = api.NewNilDateTime(live.Deployment.DeployedAt)
	if message := live.Deployment.Metadata.Message; message != nil {
		resp.Message = api.NewNilString(*message)
	} else {
		resp.Message.SetToNull()
	}
	if sha := live.Deployment.Metadata.GitSHA; sha != nil {
		resp.GitSha = api.NewNilString(*sha)
		resp.GitDirty = live.Deployment.Metadata.GitDirty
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
	resp.Origins = make([]api.Origin, len(live.Origins))
	for i, origin := range live.Origins {
		resp.Origins[i] = api.Origin(origin)
	}
	return resp, nil
}
