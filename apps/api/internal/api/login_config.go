package api

import (
	"context"
	"errors"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// WithLiveConfig wires the login config operations and makes a new project's
// default config live as the project is created. Without it the login config
// operations answer not implemented and a project starts with nothing live,
// as before.
func (h *Handler) WithLiveConfig(live *service.LiveConfigService) *Handler {
	h.liveConfig = live
	return h
}

func (h *Handler) GetLoginConfig(ctx context.Context, params api.GetLoginConfigParams) (api.GetLoginConfigRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, releaseAccess, opRead); err != nil {
		return nil, err
	}
	if h.liveConfig == nil {
		return nil, domain.ErrNotImplemented()
	}
	live, err := h.liveConfig.Live(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if live.Release == nil {
		return nil, domain.ErrReleaseNoDefault().WithMessage("the project has no login config yet: apply one with applyLoginConfig")
	}
	config := toAPILoginConfig(live)
	return &config, nil
}

func (h *Handler) ApplyLoginConfig(ctx context.Context, req *api.ApplyLoginConfigRequest, params api.ApplyLoginConfigParams) (api.ApplyLoginConfigRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, releaseAccess, opWrite); err != nil {
		return nil, err
	}
	if h.liveConfig == nil {
		return nil, domain.ErrNotImplemented()
	}

	input := service.ApplyLoginConfigInput{ProjectID: projectID}
	if set, ok := req.Set.Get(); ok {
		if err := requireBuildKindScopes(ctx, set); err != nil {
			return nil, err
		}
		bundle, err := mapBuildReleaseRequest(projectID, &api.BuildReleaseRequest{Bundle: set})
		if err != nil {
			return nil, err
		}
		input.Bundle = bundle
	}
	for _, item := range req.Remove {
		kind, err := domain.ReleasePointerKindString(string(item.Kind))
		if err != nil {
			return nil, domain.ErrLoginConfigInvalid("remove: unknown kind " + string(item.Kind))
		}
		input.Remove = append(input.Remove, service.ResourceKey{Kind: kind, Handle: item.Handle})
	}
	if message, ok := req.Message.Get(); ok {
		input.Message = &message
	}
	if expected, ok := req.ExpectedVersion.Get(); ok {
		version := string(expected)
		input.ExpectedVersion = &version
	}

	out, err := h.liveConfig.Apply(ctx, input)
	if err != nil {
		if bundleErr, ok := errors.AsType[*service.BundleValidationError](err); ok {
			return bundleValidationBadRequest(ctx, bundleErr), nil
		}
		return nil, err
	}
	config := toAPILoginConfig(out.Live)
	return &config, nil
}

func (h *Handler) UndoLoginConfig(ctx context.Context, req api.OptUndoLoginConfigReq, params api.UndoLoginConfigParams) (api.UndoLoginConfigRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, releaseAccess, opWrite); err != nil {
		return nil, err
	}
	if h.liveConfig == nil {
		return nil, domain.ErrNotImplemented()
	}
	var expected *string
	if body, ok := req.Get(); ok {
		if version, ok := body.ExpectedVersion.Get(); ok {
			v := string(version)
			expected = &v
		}
	}
	live, err := h.liveConfig.Undo(ctx, projectID, expected)
	if err != nil {
		return nil, err
	}
	config := toAPILoginConfig(live)
	return &config, nil
}

// seedLiveConfig makes a new project's default login config live, so an
// app can sign users up and in before anyone changed anything.
func (h *Handler) seedLiveConfig(ctx context.Context, projectID string) error {
	if h.liveConfig == nil {
		return nil
	}
	return h.liveConfig.Seed(ctx, projectID)
}

// serveLiveConfig serves the live login config on the origins the project
// lists now.
func (h *Handler) serveLiveConfig(ctx context.Context, projectID string) error {
	if h.liveConfig == nil {
		return nil
	}
	return h.liveConfig.Serve(ctx, projectID)
}

func toAPILoginConfig(live service.LiveConfig) api.LoginConfig {
	release := toAPIRelease(live.Release)
	config := api.LoginConfig{
		ProjectID: release.ProjectID,
		Version:   release.ID,
		AppliedAt: live.Deployment.DeployedAt,
		Origins:   live.Deployment.Origins(),
		Resources: release.Pointers,
	}
	if config.Origins == nil {
		config.Origins = []string{}
	}
	// The deployment's message says why this version went live (an undo
	// says "undo"); the release's says what the change was.
	message := live.Deployment.Metadata.Message
	if message == nil {
		message = live.Release.Metadata.Message
	}
	if message != nil {
		config.Message = api.NewOptString(*message)
	}
	return config
}
