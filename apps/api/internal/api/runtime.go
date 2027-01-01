package api

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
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

// admitOrigin refuses a request Origin the project does not admit. When the
// runtime resolver is unwired (unit tests), skip — same soft-skip as
// resolveRuntime. Production always wires WithRuntimeResolver.
//
// It returns the project it read, nil when it read none.
func (h *Handler) admitOrigin(ctx context.Context, projectID, origin string) (*domain.Project, error) {
	if h.runtime == nil {
		return nil, nil
	}
	project, err := h.projectService.Get(ctx, projectID, service.ProjectQueryOptions{})
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		// A page that is open when its project is deleted still goes on with its
		// sign-in.
		return nil, domain.ErrProjectNotFound()
	}
	if err != nil {
		return nil, domain.ErrInternal(err)
	}
	if _, err = h.runtime.Gate(ctx, project, origin); err != nil {
		return nil, err
	}
	return project, nil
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
