package api

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
	"github.com/zitadel/nextgen/internal/domain"
)

// An expand reads a resource beside the operation's own, and a person's grants
// may waive that resource's scope for their Console session. A token issued
// for them still needs it (ADR 092 §8), so every expand the spec declares
// names its scope in expandScopes, and that scope is one such a token can be
// issued with. A new expand fails here until it does.
func TestEveryExpandNamesTheScopeItReads(t *testing.T) {
	t.Parallel()
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Enum []string `json:"enum"`
			} `json:"schemas"`
		} `json:"components"`
	}
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&doc))
	var declared []string
	for name, schema := range doc.Components.Schemas {
		if !strings.HasSuffix(name, "-expand") {
			continue
		}
		require.NotEmpty(t, schema.Enum, "%s declares no values", name)
		for _, value := range schema.Enum {
			declared = append(declared, name+"/"+value)
		}
	}
	slices.Sort(declared)
	require.NotEmpty(t, declared)
	assert.Equal(t, declared, slices.Sorted(maps.Keys(expandScopes)))

	usable, err := PersonScopes()
	require.NoError(t, err)
	for expand, scope := range expandScopes {
		assert.Contains(t, usable, scope, "%s names a scope no person's token can carry", expand)
	}
}

// requireExpandCeiling holds only a token issued for a person: a Console
// session and a project secret have no ceiling here, and an expand it does
// not know is refused to such a token rather than read.
func TestRequireExpandCeiling(t *testing.T) {
	t.Parallel()
	token := func(scopes ...string) ScopeContext {
		return ScopeContext{Limited: true, Ceiling: scopes}
	}
	for _, tt := range []struct {
		name    string
		caller  ScopeContext
		schema  string
		value   string
		refused bool
	}{
		{name: "a token without the scope", caller: token("role_assignment.read"), schema: "role-assignment-expand", value: "principal", refused: true},
		{name: "a token with the scope", caller: token("role_assignment.read", "user.read"), schema: "role-assignment-expand", value: "principal"},
		{name: "a token on an expand nothing names", caller: token("role_assignment.read", "user.read"), schema: "role-assignment-expand", value: "new", refused: true},
		{name: "a credential without a ceiling", caller: ScopeContext{Scope: []string{"project.write"}}, schema: "role-assignment-expand", value: "principal"},
		{name: "a credential without a ceiling on an expand nothing names", caller: ScopeContext{}, schema: "role-assignment-expand", value: "new"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := requireExpandCeiling(WithScopeContext(t.Context(), tt.caller), tt.schema, tt.value)
			if !tt.refused {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.ErrorIs(t, err, domain.ErrAuthScopeInsufficient())
		})
	}
}
