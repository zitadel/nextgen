package api

import (
	"context"
	"errors"
	"fmt"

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
	return h.loginConfig(ctx, live)
}

func (h *Handler) ApplyLoginConfig(ctx context.Context, req *api.ApplyLoginConfigRequest, params api.ApplyLoginConfigParams) (api.ApplyLoginConfigRes, error) {
	projectID := string(params.ProjectID)
	if err := requireSignedInOnPlatform(ctx, projectID); err != nil {
		return nil, err
	}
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
		bundle, err := mapLoginConfigSet(projectID, set)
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
		// Removing a resource writes its kind as setting one does.
		if scope, ok := kindWriteScope[kind]; ok && !buildKindAllowed(ctx, scope) {
			return nil, domain.ErrReleasePermissionDenied().WithMessage(
				fmt.Sprintf("login config: removing a %s needs %s", kind, scope))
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
	return h.loginConfig(ctx, out.Live)
}

func (h *Handler) UndoLoginConfig(ctx context.Context, req api.OptUndoLoginConfigReq, params api.UndoLoginConfigParams) (api.UndoLoginConfigRes, error) {
	projectID := string(params.ProjectID)
	if err := requireSignedInOnPlatform(ctx, projectID); err != nil {
		return nil, err
	}
	if err := h.requireProjectAccess(ctx, projectID, releaseAccess, opWrite); err != nil {
		return nil, err
	}
	if h.liveConfig == nil {
		return nil, domain.ErrNotImplemented()
	}
	// An undo can change every kind the config holds, so it writes each.
	for _, scope := range buildKindScopes {
		if !buildKindAllowed(ctx, scope) {
			return nil, domain.ErrReleasePermissionDenied().WithMessage(
				"login config: undoing a change needs " + scope + ", as it may change that kind")
		}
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
	return h.loginConfig(ctx, live)
}

// kindWriteScope is the scope that writes each kind a login config holds.
var kindWriteScope = map[domain.ReleasePointerKind]string{
	domain.ReleasePointerKindSchema:         buildScopeSchemas,
	domain.ReleasePointerKindFlowDefinition: buildScopeFlowDefinitions,
	domain.ReleasePointerKindIDP:            buildScopeIdps,
	domain.ReleasePointerKindApplication:    buildScopeApplications,
	domain.ReleasePointerKindPolicy:         buildScopePolicies,
	domain.ReleasePointerKindBranding:       buildScopeBranding,
	domain.ReleasePointerKindOauth:          buildScopeOAuth,
	domain.ReleasePointerKindEmail:          buildScopeEmail,
	domain.ReleasePointerKindAuthorization:  buildScopeAuthorization,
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

// loginConfig answers with the live config. Its origins are the project's
// primary origins, every one of which serves it, or none while the project
// lists no primary origin to serve it on.
func (h *Handler) loginConfig(ctx context.Context, live service.LiveConfig) (*api.LoginConfig, error) {
	config := toAPILoginConfig(live)
	if live.Deployment == nil {
		return &config, nil
	}
	project, err := h.projectService.Get(ctx, live.Release.ProjectID, service.ProjectQueryOptions{})
	if err != nil {
		return nil, err
	}
	for _, origin := range project.Origins {
		if origin.Kind == domain.OriginKindPrimary {
			config.Origins = append(config.Origins, origin.Pattern)
		}
	}
	return &config, nil
}

func toAPILoginConfig(live service.LiveConfig) api.LoginConfig {
	config := api.LoginConfig{
		ProjectID: api.ProjectID(live.Release.ProjectID),
		Version:   api.ReleaseID(live.Release.ID),
		AppliedAt: live.Release.CreatedAt,
		Origins:   []string{},
		Resources: toAPILoginConfigResources(live.Release),
	}
	message := live.Release.Metadata.Message
	if live.Deployment != nil {
		config.AppliedAt = live.Deployment.DeployedAt
		// The deployment's message says why this version went live (an
		// undo says "undo"); the release's says what the change was.
		if live.Deployment.Metadata.Message != nil {
			message = live.Deployment.Metadata.Message
		}
	}
	if message != nil {
		config.Message = api.NewOptString(*message)
	}
	return config
}
