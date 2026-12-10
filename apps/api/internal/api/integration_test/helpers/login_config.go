//go:build postgres_integration || sqlite_integration

package helpers

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// EnsureLiveConfigService is the service behind the login config operations,
// over the same release and deployment services the handler reads.
func (h *Harness) EnsureLiveConfigService(t testing.TB) *service.LiveConfigService {
	t.Helper()
	h.liveConfigService.mutex.Lock()
	defer h.liveConfigService.mutex.Unlock()

	if h.liveConfigService.value == nil {
		h.liveConfigService.value = service.NewLiveConfigService(h.EnsureReleaseService(t), h.EnsureDeploymentService(t), BuiltinSchemaBaseURL, service.NewUndoneVersionEnder(h.EnsureServiceDB(t)))
	}
	return h.liveConfigService.value
}

// ApplyLoginConfig sets the resources of set in the project's login config
// through applyLoginConfig, and answers the config that is live after it.
func ApplyLoginConfig(t testing.TB, client *ApiClient, projectID api.ProjectID, set api.ConfigurationBundle) *api.LoginConfig {
	t.Helper()
	resp, err := client.ApplyLoginConfig(t.Context(), &api.ApplyLoginConfigRequest{
		Set: api.NewOptConfigurationBundle(set),
	}, api.ApplyLoginConfigParams{ProjectID: projectID})
	require.NoError(t, err)
	require.IsType(t, &api.LoginConfig{}, resp, "apply login config: %s", MustMarshal(t, resp))
	return resp.(*api.LoginConfig)
}

// LiveRevision is the revision the login config holds of the resource of
// kind with handle.
func LiveRevision(t testing.TB, config *api.LoginConfig, kind api.ReleasePointerKind, handle string) string {
	t.Helper()
	for _, resource := range config.Resources {
		if resource.Kind == kind && resource.Handle == handle {
			return resource.RevisionID
		}
	}
	require.Failf(t, "resource not in the login config", "%s %q in %s", kind, handle, MustMarshal(t, config))
	return ""
}

// ApplyFlowDefinition sets one flow definition in the project's login config
// and answers the id of the revision that is live.
func ApplyFlowDefinition(t testing.TB, client *ApiClient, projectID api.ProjectID, definition api.FlowDefinition) string {
	t.Helper()
	config := ApplyLoginConfig(t, client, projectID, api.ConfigurationBundle{FlowDefinitions: []api.FlowDefinition{definition}})
	return LiveRevision(t, config, api.ReleasePointerKindFlowDefinition, definition.Name)
}

// ApplyPolicy sets one policy in the project's login config and answers the
// revision that is live, read back.
func ApplyPolicy(t testing.TB, client *ApiClient, projectID api.ProjectID, policy api.PublishPolicyRequest) *api.Policy {
	t.Helper()
	var name string
	switch policy.Type {
	case api.AuthenticationPolicyInputPublishPolicyRequest:
		name = string(policy.AuthenticationPolicyInput.Policy)
	case api.ClientAdmitPolicyInputPublishPolicyRequest:
		name = string(policy.ClientAdmitPolicyInput.Policy)
	case api.FactorEnrollmentPolicyInputPublishPolicyRequest:
		name = string(policy.FactorEnrollmentPolicyInput.Policy)
	case api.PasswordSetPolicyInputPublishPolicyRequest:
		name = string(policy.PasswordSetPolicyInput.Policy)
	case api.UserCreatePolicyInputPublishPolicyRequest:
		name = string(policy.UserCreatePolicyInput.Policy)
	}
	config := ApplyLoginConfig(t, client, projectID, api.ConfigurationBundle{Policies: []api.PublishPolicyRequest{policy}})
	revision := LiveRevision(t, config, api.ReleasePointerKindPolicy, name)
	resp, err := client.GetPolicyRevision(t.Context(), api.GetPolicyRevisionParams{ProjectID: projectID, RevisionID: api.PolicyRevisionID(revision)})
	require.NoError(t, err)
	require.IsType(t, &api.Policy{}, resp, MustMarshal(t, resp))
	return resp.(*api.Policy)
}

// ApplyBranding sets the project's branding in its login config and answers
// the id of the revision that is live.
func ApplyBranding(t testing.TB, client *ApiClient, projectID api.ProjectID, branding api.Branding) string {
	t.Helper()
	config := ApplyLoginConfig(t, client, projectID, api.ConfigurationBundle{Branding: api.NewOptBranding(branding)})
	return LiveRevision(t, config, api.ReleasePointerKindBranding, "default")
}

// ApplyIdp sets one identity provider connection in the project's login
// config and answers the revision that is live, read back.
func ApplyIdp(t testing.TB, client *ApiClient, projectID api.ProjectID, connection api.IdpConnection) *api.IdpResponse {
	t.Helper()
	config := ApplyLoginConfig(t, client, projectID, api.ConfigurationBundle{Idps: []api.IdpConnection{connection}})
	revision := LiveRevision(t, config, api.ReleasePointerKindIdp, connection.Slug)
	resp, err := client.GetIdpRevision(t.Context(), api.GetIdpRevisionParams{ProjectID: projectID, RevisionID: revision})
	require.NoError(t, err)
	require.IsType(t, &api.IdpResponse{}, resp, MustMarshal(t, resp))
	return resp.(*api.IdpResponse)
}

// ApplySchema sets one user schema in the project's login config and answers
// the schema that is live, read back.
func ApplySchema(t testing.TB, client *ApiClient, projectID api.ProjectID, schema api.UserSchema) *api.Schema {
	t.Helper()
	var shape struct {
		ObjectType string `json:"objectType"`
	}
	require.NoError(t, json.Unmarshal([]byte(MustMarshal(t, schema)), &shape))
	config := ApplyLoginConfig(t, client, projectID, api.ConfigurationBundle{
		Schemas: []api.ConfigurationBundleSchemasItem{{Type: api.UserSchemaConfigurationBundleSchemasItem, UserSchema: schema}},
	})
	revision := LiveRevision(t, config, api.ReleasePointerKindSchema, shape.ObjectType)
	resp, err := client.GetSchema(t.Context(), api.GetSchemaParams{SchemaID: revision})
	require.NoError(t, err)
	require.IsType(t, &api.Schema{}, resp, MustMarshal(t, resp))
	return resp.(*api.Schema)
}
