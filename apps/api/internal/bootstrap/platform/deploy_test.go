package platform

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/openapi/endpoints/flow_definitions"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// What a server that does not seed reports when it starts: only what keeps
// the console from signing anyone in.
func TestDrift(t *testing.T) {
	const origin = "https://console.example"
	primary := func(origins ...string) *domain.Deployment {
		deployment := &domain.Deployment{OriginKind: domain.DeploymentOriginKindPrimary}
		for _, origin := range origins {
			deployment.Targets = append(deployment.Targets, domain.DeploymentTarget{Origin: origin})
		}
		return deployment
	}
	preview := &domain.Deployment{OriginKind: domain.DeploymentOriginKindPreview, Targets: []domain.DeploymentTarget{{Origin: origin}}}
	listed := []domain.Origin{{Pattern: origin, Kind: domain.OriginKindPrimary}}

	for _, tt := range []struct {
		name    string
		origins []domain.Origin
		live    []*domain.Deployment
		want    string
	}{
		{"what a seeding left", listed, []*domain.Deployment{primary(origin)}, ""},
		{"a preview beside it", listed, []*domain.Deployment{preview, primary(origin)}, ""},
		{"nothing is deployed", listed, nil, "nothing is deployed to " + origin},
		{"only a preview is deployed", listed, []*domain.Deployment{preview}, "nothing is deployed to " + origin},
		{"another public base was seeded", listed, []*domain.Deployment{primary("https://other.example")}, "nothing is deployed to " + origin},
		{"the origin was removed after the seeding", nil, []*domain.Deployment{primary(origin)}, "is not one of its primary origins"},
		{"the origin is only a preview's", []domain.Origin{{Pattern: origin, Kind: domain.OriginKindPreview}}, []*domain.Deployment{primary(origin)}, "is not one of its primary origins"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := drift(tt.origins, tt.live, origin)
			if tt.want == "" {
				assert.Empty(t, got)
				return
			}
			assert.Contains(t, got, tt.want)
		})
	}
}

func TestAddDefaultsIsWhatANewProjectStartsWith(t *testing.T) {
	const builtinBase = "https://example.com/api/schemas"

	bundle := oauthBundle(OAuth{})
	require.NoError(t, addDefaults(&bundle, builtinBase))

	assert.Equal(t, domain.PlatformProjectID, bundle.ProjectID)
	require.Len(t, bundle.Schemas, 1, "the platform user schema")
	assert.False(t, domain.SchemaDocumentHasTopLevelID(bundle.Schemas[0].Document), "a bundled schema carries no $id")

	defaults, err := flow_definitions.DefaultLoginFlowDefinitions(builtinBase, domain.PlatformProjectID)
	require.NoError(t, err)
	require.Len(t, bundle.FlowDefinitions, len(defaults), "the default login flows")
	for i, flow := range bundle.FlowDefinitions {
		assert.Equal(t, defaults[i].Name, flow.Request.Name)
	}

	require.Len(t, bundle.Policies, 2, "the recommended password policy and the default sign-up policy")
	assert.Equal(t, "password", bundle.Policies[0].Name)
	assert.InDelta(t, 15, bundle.Policies[0].Config["min_length"], 0)
	assert.Equal(t, "sign_up", bundle.Policies[1].Name)
	assert.Equal(t, map[string]any{"challenge": domain.SignupGateProvider}, bundle.Policies[1].Config)
}

// The server's oauth settings become the platform issuer's OAuth settings and
// its client admission policy, and only where the platform issuer is on.
func TestOAuthBundle(t *testing.T) {
	hosts := []string{"claude.ai", "chatgpt.com"}

	off := oauthBundle(OAuth{ClientDocumentHosts: hosts})
	assert.Nil(t, off.OAuth, "oauth.enabled off: the platform issuer stays off")
	assert.Empty(t, off.Policies, "oauth.enabled off: no issuer admits a client")

	on := oauthBundle(OAuth{Enabled: true})
	assert.Equal(t, &service.CreateOAuthSettingsInput{ProjectID: domain.PlatformProjectID, Enabled: true}, on.OAuth)
	assert.Empty(t, on.Policies, "no host named: the client admission policy is left alone")

	on = oauthBundle(OAuth{Enabled: true, ClientDocumentHosts: hosts})
	require.Len(t, on.Policies, 1)
	assert.Equal(t, domain.PolicyClientAdmission, on.Policies[0].Name)
	assert.Equal(t, map[string]any{"document_hosts": hosts}, on.Policies[0].Config)
}
