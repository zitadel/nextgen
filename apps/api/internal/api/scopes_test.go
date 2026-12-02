package api

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apigen "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

// The API's scopes follow the naming rule the consent step reads them by,
// `<group>.<verb>` in snake_case (ADR 082, amendment of 2026-12-02): the
// API declares no access or group of its own, so a scope that broke the rule
// would be shown as a change in a group with no name.
func TestDeclaredScopesFollowTheConsentNamingRule(t *testing.T) {
	t.Parallel()
	declared, err := DeclaredScopes()
	require.NoError(t, err)
	rule := regexp.MustCompile(`^[a-z][a-z_]*\.[a-z][a-z_]*$`)
	for _, scope := range declared {
		if scope == "openid" || scope == "profile" || scope == "email" {
			continue
		}
		assert.Regexp(t, rule, scope)
		assert.NotEmpty(t, domain.ScopeGroup(scope), scope)
	}
}

// The console's login, the one that asks for consent to this API, words
// every scope a person's token can carry and names its group, as a
// customer's app does for its own API: a scope without its line shows its
// raw name to the person asked to grant it.
func TestPersonScopesHaveConsentTextsInTheConsole(t *testing.T) {
	t.Parallel()
	person, err := PersonScopes()
	require.NoError(t, err)
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "console", "src", "features", "sign-in", "consent-texts.ts"))
	require.NoError(t, err)
	has := func(key string) bool { return strings.Count(string(raw), strconv.Quote(key)+":") == 3 }
	for _, scope := range person {
		assert.True(t, has("consent.scope."+scope), "a line for %s in en, de and it", scope)
		assert.True(t, has("consent.group."+domain.ScopeGroup(scope)), "a group name for %s in en, de and it", scope)
	}
}

// The scopes a token for the API can be asked to carry are the ones its
// operations name: a scope an operation names and the document does not
// declare could never be granted, and the operation never called with a
// person's token.
func TestDeclaredScopesCoverEveryOperation(t *testing.T) {
	t.Parallel()
	declared, err := DeclaredScopes()
	require.NoError(t, err)
	require.NotEmpty(t, declared)
	assert.True(t, slices.IsSorted(declared))
	assert.Contains(t, declared, "user.read")

	for name, operation := range bundledOperations(t) {
		for _, scope := range operation.scopes {
			assert.Contains(t, declared, scope, "%s names a scope the document does not declare", name)
		}
	}
}

// The scopes the MCP endpoint lists for a person's token are scopes such a
// token can use: each is declared, and each is named by an operation that
// takes the token.
func TestPersonScopesAreScopesAPersonsTokenCanUse(t *testing.T) {
	t.Parallel()
	person, err := PersonScopes()
	require.NoError(t, err)
	require.NotEmpty(t, person)
	assert.True(t, slices.IsSorted(person))
	assert.Contains(t, person, "user.read")

	declared, err := DeclaredScopes()
	require.NoError(t, err)
	usable := map[string]bool{}
	for name, operation := range bundledOperations(t) {
		if operation.schemes["oauth2"] && userBoundSessionOperations[apigen.OperationName(name)] {
			for _, scope := range operation.scopes {
				usable[scope] = true
			}
			// A project read is read with project.read.
			if projectReads[apigen.OperationName(name)] {
				usable["project.read"] = true
			}
		}
	}
	for _, scope := range person {
		assert.Contains(t, declared, scope)
		assert.True(t, usable[scope], "%s is named by no operation that takes a person's token", scope)
	}
	assert.Len(t, person, len(usable))
}
