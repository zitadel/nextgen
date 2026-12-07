package policy_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/policy"
)

const clientAdmit = "auth.client.admit"

func TestClientAdmit_Evaluate(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)

	tests := []struct {
		name           string
		config         string // nil instance when empty
		context        map[string]any
		wantViolations map[string]any
	}{
		{
			name: "no instance admits every host and needs no context",
		},
		{
			name:   "empty config admits every host",
			config: `{}`,
		},
		{
			name:    "a host the policy names",
			config:  `{"document_hosts":["claude.ai","chatgpt.com"]}`,
			context: map[string]any{"document_host": "chatgpt.com"},
		},
		{
			name:           "a host the policy does not name",
			config:         `{"document_hosts":["claude.ai","chatgpt.com"]}`,
			context:        map[string]any{"document_host": "example.com"},
			wantViolations: map[string]any{"document_hosts": []string{"claude.ai", "chatgpt.com"}},
		},
		{
			name:           "a host under one the policy names is another host",
			config:         `{"document_hosts":["claude.ai"]}`,
			context:        map[string]any{"document_host": "evil.claude.ai"},
			wantViolations: map[string]any{"document_hosts": []string{"claude.ai"}},
		},
		{
			name:           "a port makes another host",
			config:         `{"document_hosts":["claude.ai"]}`,
			context:        map[string]any{"document_host": "claude.ai:8443"},
			wantViolations: map[string]any{"document_hosts": []string{"claude.ai"}},
		},
		{
			name:           "an empty list admits no host",
			config:         `{"document_hosts":[]}`,
			context:        map[string]any{"document_host": "claude.ai"},
			wantViolations: map[string]any{"document_hosts": []string{}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var inst *policy.Instance
			if tt.config != "" {
				inst, err = policy.ParseInstance([]byte(`{"kind":"policy","operation":"auth.client.admit","config":` + tt.config + `}`))
				require.NoError(t, err)
			}
			b, err := e.Bind(t.Context(), clientAdmit, inst)
			require.NoError(t, err)
			d, err := b.Evaluate(t.Context(), tt.context)
			require.NoError(t, err)
			assert.Equal(t, tt.wantViolations == nil, d.Allow)
			assert.Equal(t, tt.wantViolations, d.Violations)
		})
	}
}

// A host, and a host with the port its client IDs name, are what an entry
// may be.
func TestClientAdmit_AcceptsHosts(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)
	inst, err := policy.ParseInstance([]byte(`{"kind":"policy","operation":"auth.client.admit","config":{"document_hosts":["claude.ai","xn--bcher-kva.example","vscode.dev:8443","a","192.0.2.7"]}}`))
	require.NoError(t, err)
	require.NoError(t, e.ValidateInstance(t.Context(), inst))
}

// The list is as large as the cost estimate lets any list be, so a policy
// that fills it still evaluates within its limit.
func TestClientAdmit_AFullListEvaluates(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)
	tpl, err := e.Template(clientAdmit)
	require.NoError(t, err)
	setting := tpl.Config["document_hosts"]

	hosts := make([]any, *setting.MaxItems)
	for i := range hosts {
		// Distinct, and each as long as an entry may be.
		hosts[i] = strings.Repeat("a", int(*setting.MaxLength)-2) + string(rune('a'+i/26)) + string(rune('a'+i%26))
	}
	b, err := e.Bind(t.Context(), clientAdmit, &policy.Instance{Kind: policy.KindPolicy, Operation: clientAdmit, Config: map[string]any{"document_hosts": hosts}})
	require.NoError(t, err)

	d, err := b.Evaluate(t.Context(), map[string]any{"document_host": hosts[len(hosts)-1]})
	require.NoError(t, err)
	assert.True(t, d.Allow)
	d, err = b.Evaluate(t.Context(), map[string]any{"document_host": strings.Repeat("b", int(*setting.MaxLength))})
	require.NoError(t, err)
	assert.False(t, d.Allow)
}

func TestClientAdmit_RejectsWhatIsNoHostList(t *testing.T) {
	e, err := policy.New()
	require.NoError(t, err)
	for name, config := range map[string]string{
		"a string":            `{"document_hosts":"claude.ai"}`,
		"an entry with space": `{"document_hosts":["claude.ai chatgpt.com"]}`,
		"a repeated entry":    `{"document_hosts":["claude.ai","claude.ai"]}`,
		"an unknown setting":  `{"hosts":["claude.ai"]}`,
		// What a host is never spelled as in a client ID, so an entry that
		// could match nothing is refused when it is published.
		"a URL":             `{"document_hosts":["https://claude.ai"]}`,
		"a path":            `{"document_hosts":["claude.ai/oauth"]}`,
		"upper case":        `{"document_hosts":["Claude.ai"]}`,
		"a pattern":         `{"document_hosts":["*.claude.ai"]}`,
		"a trailing dot":    `{"document_hosts":["claude.ai."]}`,
		"a port too long":   `{"document_hosts":["claude.ai:123456"]}`,
		"an IPv6 literal":   `{"document_hosts":["[2001:db8::1]"]}`,
		"an entry too long": `{"document_hosts":["` + strings.Repeat("a", 65) + `"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			inst, err := policy.ParseInstance([]byte(`{"kind":"policy","operation":"auth.client.admit","config":` + config + `}`))
			require.NoError(t, err)
			require.ErrorIs(t, e.ValidateInstance(t.Context(), inst), policy.ErrInvalidInstance)
		})
	}
}
