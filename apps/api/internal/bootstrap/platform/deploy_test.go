package platform

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/openapi/endpoints/flow_definitions"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func TestDeployedByNewerBuild(t *testing.T) {
	earlier := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	later := earlier.Add(time.Hour)
	primary := func(message string) *domain.Deployment {
		return &domain.Deployment{OriginKind: domain.DeploymentOriginKindPrimary, Metadata: domain.DeploymentMetadata{Message: &message}}
	}
	builtAt := func(when time.Time) string { return platformDeployPrefix + when.Format(time.RFC3339) }
	preview := &domain.Deployment{OriginKind: domain.DeploymentOriginKindPreview}

	for _, tt := range []struct {
		name string
		live []*domain.Deployment
		own  time.Time
		want bool
	}{
		{"nothing is live", nil, earlier, false},
		{"a later build is live", []*domain.Deployment{primary(builtAt(later))}, earlier, true},
		{"the same build is live", []*domain.Deployment{primary(builtAt(earlier))}, earlier, false},
		{"an earlier build is live", []*domain.Deployment{primary(builtAt(earlier))}, later, false},
		{"a development build always deploys", []*domain.Deployment{primary(builtAt(later))}, time.Time{}, false},
		{"a release replaces a development build", []*domain.Deployment{primary(builtAt(time.Time{}))}, earlier, false},
		{"a deployment of someone else's says nothing", []*domain.Deployment{primary("by hand")}, earlier, false},
		{"a preview is not what the console is served", []*domain.Deployment{preview, primary(builtAt(later))}, earlier, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, deployedByNewerBuild(tt.live, tt.own))
		})
	}
}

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

func TestPlatformBundleIsTheServersDefaults(t *testing.T) {
	const builtinBase = "https://example.com/api/schemas"

	bundle, err := platformBundle(builtinBase, OAuth{})
	require.NoError(t, err)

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
	assert.Equal(t, "auth.factor.password.set", bundle.Policies[0].Operation)
	assert.InDelta(t, 15, bundle.Policies[0].Config["min_length"], 0)
	assert.Equal(t, "user.create", bundle.Policies[1].Operation)
	assert.Equal(t, map[string]any{"challenge": domain.SignupGateProvider}, bundle.Policies[1].Config)
	assert.Nil(t, bundle.OAuth, "oauth.enabled off: the platform issuer stays off")

	bundle, err = platformBundle(builtinBase, OAuth{Enabled: true})
	require.NoError(t, err)
	assert.Equal(t, &service.CreateOAuthSettingsInput{ProjectID: domain.PlatformProjectID, Enabled: true}, bundle.OAuth)
	assert.Len(t, bundle.FlowDefinitions, len(defaults), "the login flows stay with the OAuth settings")
	assert.Len(t, bundle.Policies, 2, "no host named: no client admission policy, so a document from any host is admitted")
}

// oauth.client_document_hosts becomes the platform project's client
// admission policy, and only where the platform issuer is on.
func TestPlatformBundleCarriesTheClientAdmissionPolicy(t *testing.T) {
	const builtinBase = "https://example.com/api/schemas"
	hosts := []string{"claude.ai", "chatgpt.com"}

	bundle, err := platformBundle(builtinBase, OAuth{Enabled: true, ClientDocumentHosts: hosts})
	require.NoError(t, err)
	require.Len(t, bundle.Policies, 3)
	assert.Equal(t, service.OperationClientAdmit, bundle.Policies[2].Operation)
	assert.Equal(t, map[string]any{"document_hosts": hosts}, bundle.Policies[2].Config)

	bundle, err = platformBundle(builtinBase, OAuth{ClientDocumentHosts: hosts})
	require.NoError(t, err)
	assert.Len(t, bundle.Policies, 2, "oauth.enabled off: no issuer admits a client")
}

// oauth.trusted_assertion_issuers becomes one identity assertion connection
// per issuer, mapping its people into the teams the setting names, and only
// where the platform issuer is on.
func TestPlatformBundleCarriesTheAssertionConnections(t *testing.T) {
	const builtinBase = "https://example.com/api/schemas"
	issuers := []AssertionIssuer{
		{Issuer: "https://assertions.example/issuers/org-1", TeamIDs: []string{"team_staff", "team_support"}},
		{Issuer: "https://assertions.example/issuers/org-2", TeamIDs: []string{"team_other"}},
	}

	bundle, err := platformBundle(builtinBase, OAuth{Enabled: true, AssertionIssuers: issuers})
	require.NoError(t, err)
	require.Len(t, bundle.IDPs, 2)
	assert.JSONEq(t, `{
		"slug": "assertion-issuer-3a8b9a25e3ec",
		"protocol": "identity_assertion",
		"display_name": "assertions.example",
		"identity_assertion": {"issuer": "https://assertions.example/issuers/org-1"},
		"teams": [{"team": "team_staff"}, {"team": "team_support"}]
	}`, string(bundle.IDPs[0].Document))
	assert.Equal(t, 1, bundle.IDPs[1].Index)

	// The slug is the issuer's alone, so a change of teams revises the
	// connection and a restart finds it again.
	again, err := platformBundle(builtinBase, OAuth{Enabled: true, AssertionIssuers: []AssertionIssuer{
		{Issuer: "https://assertions.example/issuers/org-1", TeamIDs: []string{"team_other"}},
	}})
	require.NoError(t, err)
	var first, changed struct {
		Slug string `json:"slug"`
	}
	require.NoError(t, json.Unmarshal(bundle.IDPs[0].Document, &first))
	require.NoError(t, json.Unmarshal(again.IDPs[0].Document, &changed))
	assert.Equal(t, first.Slug, changed.Slug)

	bundle, err = platformBundle(builtinBase, OAuth{AssertionIssuers: issuers})
	require.NoError(t, err)
	assert.Empty(t, bundle.IDPs, "oauth.enabled off: no issuer takes an assertion")
}
