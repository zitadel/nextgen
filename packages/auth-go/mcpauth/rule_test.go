package mcpauth

import (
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
