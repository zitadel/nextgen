package mcpauth

import (
	"encoding/json"
	"fmt"
	"testing"

	"go.zitadel.com/auth/dialect"
)

func TestParseRule(t *testing.T) {
	t.Parallel()
	a, ok, err := parseRule(Rule(ZitadelAccess{Roles: []string{"admin"}, Callers: []dialect.ZitadelPrincipalKind{dialect.ServiceKind()}}))
	if err != nil || !ok || a.Roles[0] != "admin" || a.Callers[0] != dialect.ServiceKind() {
		t.Fatal(a, ok, err)
	}
	if _, ok, err := parseRule(nil); ok || err != nil {
		t.Fatal("no rule")
	}
	for name, value := range map[string]any{
		"unknown key":     map[string]any{"rols": []string{"a"}},
		"wrong type":      map[string]any{"public": "false"},
		"empty string":    map[string]any{"roles": []string{""}},
		"zero age":        map[string]any{"login": map[string]any{"maxAgeSeconds": 0}},
		"empty callers":   map[string]any{"callers": []string{}},
		"other caller":    map[string]any{"callers": []string{"robot"}},
		"public and more": map[string]any{"public": true, "roles": []string{"a"}},
		"not an object":   "public",
		"null":            nil,
	} {
		if _, _, err := parseRule(map[string]any{AccessKey: value}); err == nil {
			t.Error(name)
		}
	}
}

func TestRuleWritesTheVisibility(t *testing.T) {
	t.Parallel()
	for _, everyone := range []bool{true, false} {
		raw, err := json.Marshal(Rule(ZitadelAccess{VisibleToEveryone: &everyone}))
		if want := fmt.Sprintf(`{"com.zitadel/access":{"visibleToEveryone":%t}}`, everyone); err != nil || string(raw) != want {
			t.Error(string(raw), err)
		}
	}
}

func TestRuleWritesTheProof(t *testing.T) {
	t.Parallel()
	raw, err := json.Marshal(Rule(ZitadelAccess{Proof: ProofDPoP()}))
	if err != nil || string(raw) != `{"com.zitadel/access":{"proof":"dpop"}}` {
		t.Fatal(string(raw), err)
	}
	if a, ok, err := parseRule(Rule(ZitadelAccess{Proof: ProofDPoP()})); !ok || err != nil || a.Proof != ProofDPoP() {
		t.Fatal(a, ok, err)
	}
	for _, bad := range []any{"mtls", "", "DPoP", true, nil} {
		if _, _, err := parseRule(map[string]any{AccessKey: map[string]any{"proof": bad}}); err == nil {
			t.Error(bad)
		}
	}
	if _, _, err := parseRule(map[string]any{AccessKey: map[string]any{"public": true, "proof": "dpop"}}); err == nil {
		t.Error("public with a proof")
	}
}
