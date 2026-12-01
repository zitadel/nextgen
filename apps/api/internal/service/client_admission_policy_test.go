package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/policy"
	"github.com/zitadel/nextgen/internal/service"
)

// deploymentPolicy is the auth.client.admit policy of one deployment's
// release: its config, nil when the release pins none, or the error reading
// it ends in.
type deploymentPolicy struct {
	deploymentID string
	config       map[string]any
	err          error
}

func (d deploymentPolicy) ResolveDeploymentPolicy(_ context.Context, projectID, deploymentID, operation string) (*policy.Instance, error) {
	if projectID != "proj_1" || deploymentID != d.deploymentID || operation != service.OperationClientAdmit {
		return nil, errors.New("resolved another project's, deployment's or operation's policy")
	}
	if d.err != nil {
		return nil, d.err
	}
	if d.config == nil {
		return nil, nil
	}
	return &policy.Instance{Kind: policy.KindPolicy, Operation: operation, Config: d.config}, nil
}

func newClientAdmission(t testing.TB, resolver service.DeploymentPolicyResolver) *service.ClientAdmissionPolicy {
	t.Helper()
	gate, err := service.NewClientAdmissionPolicy(mustPolicyEngine(t), resolver)
	require.NoError(t, err)
	return gate
}

func TestNewClientAdmissionPolicy_RequiresTheOperationTemplate(t *testing.T) {
	empty, err := policy.New(policy.WithTemplates())
	require.NoError(t, err)
	_, err = service.NewClientAdmissionPolicy(empty, deploymentPolicy{})
	require.Error(t, err)
}

func TestClientAdmissionPolicy_Check(t *testing.T) {
	t.Parallel()
	const claude = "https://claude.ai/oauth/claude-code-client-metadata"
	named := map[string]any{"document_hosts": []any{"claude.ai", "vscode.dev:8443"}}
	longHost := "https://" + strings.Repeat("a", 61) + ".example/client.json"

	tests := []struct {
		name     string
		config   map[string]any
		clientID string
		wantErr  error
	}{
		{name: "no policy admits any host", clientID: "https://example.com/client.json"},
		{name: "a policy that sets nothing admits any host", config: map[string]any{}, clientID: "https://example.com/client.json"},
		{name: "a host the policy names", config: named, clientID: claude},
		{name: "a host the policy names with its port", config: named, clientID: "https://vscode.dev:8443/client.json"},
		{name: "a host the policy does not name", config: named, clientID: "https://example.com/client.json", wantErr: domain.ErrClientDocumentNotAdmitted()},
		{name: "a host under one the policy names", config: named, clientID: "https://attacker.claude.ai/client.json", wantErr: domain.ErrClientDocumentNotAdmitted()},
		{name: "a named host on another port", config: named, clientID: "https://claude.ai:8443/client.json", wantErr: domain.ErrClientDocumentNotAdmitted()},
		{name: "a named host without its port", config: named, clientID: "https://vscode.dev/client.json", wantErr: domain.ErrClientDocumentNotAdmitted()},
		{name: "a policy that names no host admits none", config: map[string]any{"document_hosts": []any{}}, clientID: claude, wantErr: domain.ErrClientDocumentNotAdmitted()},
		// A host longer than a list entry may be is in no list. Asked of
		// the rule, it would cost more than the rule was estimated to.
		{name: "a host longer than any entry, with a policy", config: named, clientID: longHost, wantErr: domain.ErrClientDocumentNotAdmitted()},
		{name: "a host longer than any entry, without a policy", clientID: longHost},
		// What is no document URL is refused before any policy is read.
		{name: "not https", config: named, clientID: "http://claude.ai/client.json", wantErr: domain.ErrClientDocumentInvalid("")},
		{name: "no path", config: named, clientID: "https://claude.ai", wantErr: domain.ErrClientDocumentInvalid("")},
		{name: "a host in upper case", config: named, clientID: "https://Claude.ai/client.json", wantErr: domain.ErrClientDocumentInvalid("")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gate := newClientAdmission(t, deploymentPolicy{deploymentID: "dep_1", config: tt.config})
			err := gate.Check(t.Context(), "proj_1", "dep_1", tt.clientID)
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

// The gate fails closed: a policy that cannot be read admits nobody, and
// what the resolver says of the deployment is the caller's answer.
func TestClientAdmissionPolicy_FailsClosed(t *testing.T) {
	t.Parallel()
	const clientID = "https://claude.ai/client.json"
	for _, tt := range []struct {
		name    string
		policy  deploymentPolicy
		wantErr error
	}{
		{name: "the release was revoked", policy: deploymentPolicy{deploymentID: "dep_1", err: domain.ErrReleaseRevoked()}, wantErr: domain.ErrReleaseRevoked()},
		{name: "the project has no such deployment", policy: deploymentPolicy{deploymentID: "dep_1", err: domain.ErrDeploymentNotFound()}, wantErr: domain.ErrDeploymentNotFound()},
		{name: "the policy cannot be read", policy: deploymentPolicy{deploymentID: "dep_1", err: errors.New("boom")}, wantErr: domain.ErrInternal(nil)},
		{name: "another deployment's policy", policy: deploymentPolicy{deploymentID: "dep_2"}, wantErr: domain.ErrInternal(nil)},
		{
			// A stored instance the template no longer takes binds nothing.
			name:    "a stored policy the template rejects",
			policy:  deploymentPolicy{deploymentID: "dep_1", config: map[string]any{"document_hosts": []any{"https://claude.ai"}}},
			wantErr: domain.ErrInternal(nil),
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := newClientAdmission(t, tt.policy).Check(t.Context(), "proj_1", "dep_1", clientID)
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestClientAdmissionConfig(t *testing.T) {
	t.Parallel()
	hosts := []string{"claude.ai", "chatgpt.com"}
	config := service.ClientAdmissionConfig(hosts)
	assert.Equal(t, map[string]any{"document_hosts": []string{"claude.ai", "chatgpt.com"}}, config)

	engine := mustPolicyEngine(t)
	require.NoError(t, engine.ValidateInstance(t.Context(), &policy.Instance{Kind: policy.KindPolicy, Operation: service.OperationClientAdmit, Config: config}))
	// The caller's list stays its own.
	config["document_hosts"].([]string)[0] = "example.com"
	assert.Equal(t, "claude.ai", hosts[0])
}
