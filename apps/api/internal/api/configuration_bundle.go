package api

import (
	"context"
	"fmt"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// The bundle an apply carries, read into the service's input, and the
// answers for the release and deployment errors the apply can raise.

// buildKindAllowed reports whether the credential may build a release with
// the kind that scope writes. A person's session carries no scopes, and the
// role gate decides for it; a person's token carries its scopes in its
// ceiling, never in Scope; a project secret carries the scope or is the full
// secret.
func buildKindAllowed(ctx context.Context, scope string) bool {
	if sc, ok := GetScopeContext(ctx); ok && sc.PrincipalType == domain.AuthzPrincipalTypeUser {
		return withinCeiling(ctx, scope)
	}
	return hasGranularOrOperator(ctx, scope)
}

// Each kind a configuration bundle can hold is built with the scope that
// writes it. publishConfiguration checks these in its handler rather than in its
// document, so [PersonScopes] adds them for a person's token too.
const (
	buildScopeSchemas         = "schema.write"
	buildScopeFlowDefinitions = "flow_definition.write"
	buildScopeIdps            = "connection.write"
	buildScopeApplications    = "application.write"
	buildScopePolicies        = "policy.write"
	buildScopeBranding        = "branding.write"
	buildScopeOAuth           = "oauth_settings.write"
)

// buildKindScopes are the scopes [requireBuildKindScopes] can ask for.
var buildKindScopes = []string{
	buildScopeSchemas, buildScopeFlowDefinitions, buildScopeIdps, buildScopeApplications,
	buildScopePolicies, buildScopeBranding, buildScopeOAuth,
}

func requireBuildKindScopes(ctx context.Context, bundle api.ConfigurationBundle) error {
	checks := []struct {
		needed bool
		scope  string
		kind   string
	}{
		{len(bundle.Schemas) > 0, buildScopeSchemas, "schemas"},
		{len(bundle.FlowDefinitions) > 0, buildScopeFlowDefinitions, "flow_definitions"},
		{len(bundle.Connections) > 0, buildScopeIdps, "connections"},
		{len(bundle.Applications) > 0, buildScopeApplications, "applications"},
		{len(bundle.Policies) > 0, buildScopePolicies, "policies"},
		{bundle.Branding.IsSet(), buildScopeBranding, "branding"},
		{bundle.OAuth.IsSet(), buildScopeOAuth, "oauth"},
	}
	for _, check := range checks {
		if !check.needed {
			continue
		}
		if buildKindAllowed(ctx, check.scope) {
			continue
		}
		return domain.ErrReleasePermissionDenied().WithMessage(
			fmt.Sprintf("release: building with %s needs %s", check.kind, check.scope))
	}
	return nil
}

// mapConfigurationBundle reads a save's bundle into the service's input.
func mapConfigurationBundle(projectID string, bundle api.ConfigurationBundle) (service.BuildReleaseInput, error) {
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
		svcReq, err := mapCreateRequestToService(&api.CreateFlowDefinitionRequest{
			FlowDefinition: definition,
		}, projectID)
		if err != nil {
			return input, err
		}
		input.FlowDefinitions = append(input.FlowDefinitions, service.BuildFlowDefinition{
			Index:   i,
			Request: svcReq,
		})
	}

	for i, idp := range bundle.Connections {
		doc, err := idp.MarshalJSON()
		if err != nil {
			return input, domain.ErrReleaseInvalid("connection is not serialisable", err)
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
		name, config, err := fromAPIPublishPolicy(item)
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
	return input, nil
}

// releaseContentHashWirePrefix names the digest's algorithm on the wire.

const releaseContentHashWirePrefix = "sha256:"

func toAPIReleaseContentHash(hash string) api.ReleaseContentHash {
	return api.ReleaseContentHash(releaseContentHashWirePrefix + hash)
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
	case domain.ErrReleaseRevoked().Code, domain.ErrReleaseNotDeployed(nil).Code, domain.ErrReleaseNoDefault().Code, domain.ErrReleaseInUse(domain.ReleaseInUseDetails{}).Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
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
