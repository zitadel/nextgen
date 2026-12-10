package api

import (
	"context"
	"fmt"
	"maps"
	"net/http"

	"github.com/zitadel/nextgen/api/openapi/endpoints/flow_definitions"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/service"
)

// buildKindAllowed reports whether the credential may change the login
// config's resources of the kind that scope writes. A person's session carries no scopes, and the
// role gate decides for it; a person's token carries its scopes in its
// ceiling, never in Scope; a project secret carries the scope or is the full
// secret.
func buildKindAllowed(ctx context.Context, scope string) bool {
	if sc, ok := GetScopeContext(ctx); ok && sc.PrincipalType == domain.AuthzPrincipalTypeUser {
		return withinCeiling(ctx, scope)
	}
	return hasGranularOrOperator(ctx, scope)
}

// Each kind a login config holds is set with the scope that writes it.
// applyLoginConfig checks these in its handler rather than in its document,
// so [PersonScopes] adds them for a person's token too.
const (
	buildScopeSchemas         = "schema.write"
	buildScopeFlowDefinitions = "flow_definition.write"
	buildScopeIdps            = "idp.write"
	buildScopeApplications    = "application.write"
	buildScopePolicies        = "policy.write"
	buildScopeBranding        = "branding.write"
	buildScopeOAuth           = "oauth_settings.write"
	buildScopeEmail           = "email.write"
	buildScopeAuthorization   = "authorization.write"
)

// buildKindScopes are the scopes [requireBuildKindScopes] can ask for.
var buildKindScopes = []string{
	buildScopeSchemas, buildScopeFlowDefinitions, buildScopeIdps, buildScopeApplications,
	buildScopePolicies, buildScopeBranding, buildScopeOAuth, buildScopeEmail, buildScopeAuthorization,
}

func requireBuildKindScopes(ctx context.Context, bundle api.ConfigurationBundle) error {
	checks := []struct {
		needed bool
		scope  string
		kind   string
	}{
		{len(bundle.Schemas) > 0, buildScopeSchemas, "schemas"},
		{len(bundle.FlowDefinitions) > 0, buildScopeFlowDefinitions, "flow_definitions"},
		{len(bundle.Idps) > 0, buildScopeIdps, "idps"},
		{len(bundle.Applications) > 0, buildScopeApplications, "applications"},
		{len(bundle.Policies) > 0, buildScopePolicies, "policies"},
		{bundle.Branding.IsSet(), buildScopeBranding, "branding"},
		{bundle.OAuth.IsSet(), buildScopeOAuth, "oauth"},
		{bundle.Email.IsSet(), buildScopeEmail, "email"},
		{bundle.Authorization.IsSet(), buildScopeAuthorization, "authorization"},
	}
	for _, check := range checks {
		if !check.needed {
			continue
		}
		if buildKindAllowed(ctx, check.scope) {
			continue
		}
		return domain.ErrReleasePermissionDenied().WithMessage(
			fmt.Sprintf("login config: setting %s needs %s", check.kind, check.scope))
	}
	return nil
}

// mapLoginConfigSet maps the resources a login config change sets to the
// service's input.
func mapLoginConfigSet(projectID string, bundle api.ConfigurationBundle) (service.BuildReleaseInput, error) {
	input := service.BuildReleaseInput{ProjectID: projectID}

	for i, item := range bundle.Schemas {
		switch item.Type {
		case api.UserSchemaConfigurationBundleSchemasItem:
			doc, err := item.UserSchema.MarshalJSON()
			if err != nil {
				return input, domain.ErrReleaseInvalid("schema is not serialisable", err)
			}
			input.Schemas = append(input.Schemas, service.BuildSchema{Index: i, Document: doc})
		case api.SchemaURLConfigurationBundleSchemasItem:
			input.Schemas = append(input.Schemas, service.BuildSchema{
				Index: i,
				URL:   item.SchemaURL.URL.String(),
			})
		default:
			return input, domain.ErrReleaseInvalid(fmt.Sprintf("unknown schema kind %q", item.Type), nil)
		}
	}

	for i, definition := range bundle.FlowDefinitions {
		svcReq, err := flowDefinitionRequest(projectID, definition)
		if err != nil {
			return input, err
		}
		input.FlowDefinitions = append(input.FlowDefinitions, service.BuildFlowDefinition{
			Index:   i,
			Request: svcReq,
		})
	}

	for i, idp := range bundle.Idps {
		doc, err := idp.MarshalJSON()
		if err != nil {
			return input, domain.ErrReleaseInvalid("idp is not serialisable", err)
		}
		input.IDPs = append(input.IDPs, service.BuildIDP{Index: i, Document: doc})
	}

	for i, application := range bundle.Applications {
		doc, err := application.MarshalJSON()
		if err != nil {
			return input, domain.ErrReleaseInvalid("application is not serialisable", err)
		}
		input.Applications = append(input.Applications, service.BuildApplication{Index: i, Document: doc})
	}

	for i, item := range bundle.Policies {
		name, config, err := fromAPIPolicyInput(item)
		if err != nil {
			return input, err
		}
		input.Policies = append(input.Policies, service.BuildPolicy{Index: i, Name: name, Config: config})
	}

	if branding, ok := bundle.Branding.Get(); ok {
		input.Branding = &service.CreateBrandingInput{
			ProjectID:      projectID,
			Layout:         string(branding.Layout.Value),
			LiquidTemplate: branding.LiquidTemplate.Value,
			LogoURL:        optURIString(branding.LogoURL),
			HeroURL:        optURIString(branding.HeroURL),
			Theme:          brandingThemeFromAPI(branding.Theme),
			Typography:     brandingTypographyFromAPI(branding.Typography),
			Shape:          brandingShapeFromAPI(branding.Shape),
		}
	}

	if settings, ok := bundle.OAuth.Get(); ok {
		input.OAuth = &service.CreateOAuthSettingsInput{
			ProjectID: projectID,
			Enabled:   settings.Enabled,
		}
	}

	if settings, ok := bundle.Email.Get(); ok {
		input.Email = emailSettingsFromAPI(projectID, settings)
	}
	if model, ok := bundle.Authorization.Get(); ok {
		input.Authorization = &service.CreateAuthorizationModelInput{Model: model.Model}
	}
	return input, nil
}

// bundleValidationBadRequest answers a bundle the service refused with the
// typed 400, one item per rejected resource. The line carries every
// resource's refusal through the parent.
func bundleValidationBadRequest(ctx context.Context, err *service.BundleValidationError) *api.LoginConfigBadRequest {
	errlog.Log(ctx, domain.ErrReleaseInvalid(nil, err))
	resources := make([]api.BundleResourceError, 0, len(err.Resources))
	for _, failure := range err.Resources {
		item := api.BundleResourceError{
			Code:    api.ErrorCode(failure.Err.Code),
			Message: failure.Err.Message,
			Kind:    api.ReleasePointerKind(failure.Kind.String()),
			Index:   failure.Index,
		}
		if failure.Handle != "" {
			item.Handle = api.NewOptString(failure.Handle)
		}
		if raw, ok := marshalErrorDetails(failure.Err.Details); ok {
			item.Details = api.NewOptBundleResourceErrorDetails(api.BundleResourceErrorDetails{
				"details": raw,
			})
		}
		resources = append(resources, item)
	}
	return &api.LoginConfigBadRequest{
		Code:    api.ErrorCode(domain.ErrReleaseInvalid(nil, nil).Code),
		Message: domain.ErrReleaseInvalid(nil, nil).Message,
		Details: api.NewOptLoginConfigBadRequestDetails(api.LoginConfigBadRequestDetails{
			Resources: resources,
		}),
	}
}

/* ---------------- CONVERTERS ---------------- */

func toAPILoginConfigResources(entity *domain.Release) []api.LoginConfigResource {
	resources := make([]api.LoginConfigResource, len(entity.Pointers))
	for i, pointer := range entity.Pointers {
		resources[i] = api.LoginConfigResource{
			Kind:       api.ReleasePointerKind(pointer.Kind.String()),
			Handle:     pointer.Handle,
			RevisionID: pointer.RevisionID,
		}
	}
	return resources
}

// releaseErrorResponse maps the release error codes onto statuses. A pinned
// revision that does not exist is the caller's mistake about their own
// project, so it is a 400 naming the pointer rather than a 404 about the
// release, which does not exist yet either way.
func releaseErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrReleaseNotFound().Code, domain.ErrReleaseProjectNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrReleaseInvalid(nil, nil).Code,
		domain.ErrReleaseRevisionNotFound(nil).Code,
		domain.ErrReleaseRevisionUnpinnable(nil).Code,
		domain.ErrReleaseUnresolvedReference().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrReleasePermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrReleaseRevoked().Code, domain.ErrReleaseNotDeployed(nil).Code, domain.ErrReleaseNoDefault().Code, domain.ErrReleaseInUse(domain.ReleaseInUseDetails{}).Code,
		domain.ErrLoginConfigConflict("").Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

// flowDefinitionRequest maps a flow definition of a login config change to
// the service's request.
func flowDefinitionRequest(projectID string, definition api.FlowDefinition) (service.FlowDefinitionRequest, error) {
	svcReq := service.FlowDefinitionRequest{
		ProjectID:     projectID,
		Name:          definition.GetName(),
		UserSchema:    definition.GetUserSchema(),
		SchemaVersion: "1.0.0",
		Purposes:      maps.Clone(map[string]string(definition.GetPurposes())),
		Audience:      flow_definitions.AudienceFromAPI(definition.GetAudience()),
	}
	steps, err := flow_definitions.StepsFromAPI(definition.GetSteps())
	if err != nil {
		return svcReq, err
	}
	svcReq.Steps = steps
	return svcReq, nil
}

// deploymentErrorResponse maps the deployment error codes onto statuses.
// dep.conflict is the failed expected_deployment_id check: the 409 details
// carry the deployment the write would replace.
func deploymentErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrDeploymentNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrDeploymentConflict(domain.DeploymentConflictDetails{}).Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrDeploymentInvalid().Code, domain.ErrDeploymentVariablesMissing(domain.DeploymentOriginKindPrimary, nil).Code,
		domain.ErrDeploymentVariablesNotSecret(domain.DeploymentOriginKindPrimary, nil).Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrDeploymentPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	default:
		return internalErrorResponse(err)
	}
}

// fromAPIPolicyInput reads the policy name and its settings from the typed
// request. A setting left out stays out of the map: it is off, not zero.
func fromAPIPolicyInput(req api.PublishPolicyRequest) (string, map[string]any, error) {
	switch req.Type {
	case api.AuthenticationPolicyInputPublishPolicyRequest:
		in := req.AuthenticationPolicyInput
		return string(in.Policy), fromAPIAuthenticationConfig(in.Config), nil
	case api.ClientAdmitPolicyInputPublishPolicyRequest:
		in := req.ClientAdmitPolicyInput
		return string(in.Policy), fromAPIClientAdmitConfig(in.Config), nil
	case api.FactorEnrollmentPolicyInputPublishPolicyRequest:
		in := req.FactorEnrollmentPolicyInput
		return string(in.Policy), fromAPIFactorEnrollmentConfig(in.Config), nil
	case api.PasswordSetPolicyInputPublishPolicyRequest:
		in := req.PasswordSetPolicyInput
		return string(in.Policy), fromAPIPasswordSetConfig(in.Config), nil
	case api.UserCreatePolicyInputPublishPolicyRequest:
		in := req.UserCreatePolicyInput
		return string(in.Policy), fromAPIUserCreateConfig(in.Config), nil
	default:
		return "", nil, domain.ErrPolicyInvalid(nil, nil).WithMessage("policy: invalid: unknown policy")
	}
}
