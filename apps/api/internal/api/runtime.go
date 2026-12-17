package api

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// resolveRuntime decides which release serves a request from Origin and puts
// the answer on the context.
func (h *Handler) resolveRuntime(ctx context.Context, projectID, origin string) (context.Context, error) {
	if h.runtime == nil {
		return ctx, nil
	}
	resolution, err := h.runtime.Resolve(ctx, projectID, origin)
	if err != nil {
		return ctx, err
	}
	return service.WithRuntimeResolution(ctx, resolution), nil
}

// resolvePrimaryRuntime puts the project's newest primary deployment on the
// context, ignoring the request's Origin.
func (h *Handler) resolvePrimaryRuntime(ctx context.Context, projectID string) (context.Context, error) {
	if h.runtime == nil {
		return ctx, nil
	}
	resolution, err := h.runtime.ResolvePrimary(ctx, projectID)
	if err != nil {
		return ctx, err
	}
	return service.WithRuntimeResolution(ctx, resolution), nil
}

// withSealedRuntime puts the sealed release back on the context and refuses
// when it was revoked since create. No-op when nothing was sealed.
func (h *Handler) withSealedRuntime(ctx context.Context, projectID, deploymentID, releaseID string) (context.Context, error) {
	if releaseID == "" || h.releaseService == nil {
		return ctx, nil
	}
	if deploymentID != "" && h.pool != nil {
		dep, rel, err := h.pool.Statements().GetDeploymentWithRelease(ctx, projectID, deploymentID)
		if err == nil && rel != nil && rel.ID == releaseID {
			if rel.Revoked() {
				return ctx, domain.ErrReleaseRevoked()
			}
			return service.WithRuntimeResolution(ctx, &service.RuntimeResolution{
				Deployment: dep,
				Release:    rel,
			}), nil
		}
	}
	release, err := h.releaseService.Get(ctx, projectID, releaseID)
	if err != nil {
		return ctx, err
	}
	if release.Revoked() {
		return ctx, domain.ErrReleaseRevoked()
	}
	resolution := &service.RuntimeResolution{Release: release}
	if deploymentID != "" && h.pool != nil {
		dep, err := h.pool.Statements().GetDeploymentByID(ctx, projectID, deploymentID)
		if err != nil {
			return ctx, err
		}
		resolution.Deployment = dep
	}
	return service.WithRuntimeResolution(ctx, resolution), nil
}

// withResolvedProject puts project on the request's runtime resolution, so
// services that need the project take it from there instead of reading it
// again. The resolution on ctx is copied, never changed in place.
func withResolvedProject(ctx context.Context, project *domain.Project) context.Context {
	resolution := service.RuntimeResolution{}
	if served := service.RuntimeResolutionFromContext(ctx); served != nil {
		resolution = *served
	}
	resolution.Project = project
	return service.WithRuntimeResolution(ctx, &resolution)
}
