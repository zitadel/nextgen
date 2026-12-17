package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	openapibundled "github.com/zitadel/nextgen/api/openapi/bundled"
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

// A grant of only the scopes that read, which the consent step ticks to start
// with, reaches only operations that read and that neither take nor return a
// secret: a scope named `.read` that also gated a change would be granted by
// the person's first click on Allow.
func TestReadScopesReachOnlyReads(t *testing.T) {
	t.Parallel()
	var document struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&document))
	reads := 0
	for _, item := range document.Paths {
		for method, raw := range item {
			var operation struct {
				OperationID   string                `json:"operationId"`
				Security      []map[string][]string `json:"security"`
				ReadOnly      bool                  `json:"x-zitadel-read-only"`
				ReturnsSecret bool                  `json:"x-zitadel-returns-secret"`
				TakesSecret   bool                  `json:"x-zitadel-takes-secret"`
			}
			if json.Unmarshal(raw, &operation) != nil || operation.OperationID == "" {
				continue
			}
			name, admitted := personOperation(operation.OperationID)
			if !admitted {
				continue
			}
			for _, requirement := range operation.Security {
				needed, ok := requirement["oauth2"]
				if !ok || len(needed) == 0 {
					continue
				}
				readsAlone := !slices.ContainsFunc(needed, func(scope string) bool {
					return domain.ScopeAccessOf(scope) != domain.ScopeAccessRead && !personScopeCovers([]string{scopeProjectRead}, name, scope)
				})
				if !readsAlone {
					continue
				}
				reads++
				assert.True(t, method == "get" || operation.ReadOnly, "%s is reached by %v alone and changes something", operation.OperationID, needed)
				assert.False(t, operation.ReturnsSecret || operation.TakesSecret, "%s is reached by %v alone and handles a secret", operation.OperationID, needed)
			}
		}
	}
	assert.NotZero(t, reads, "the check reached no operation")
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

// The account's connected apps word each scope of the API from the component's
// own locales, because the login's consent step does not ship them: a scope
// without its default line shows its raw name in the list of apps a person
// has connected.
func TestPersonScopesHaveConnectedAppsTextsInTheComponent(t *testing.T) {
	t.Parallel()
	person, err := PersonScopes()
	require.NoError(t, err)
	for _, language := range []string{"en", "de", "it"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packages", "components", "src", "orchestrator", "locales", language+".ts"))
		require.NoError(t, err)
		has := func(key string) bool { return strings.Count(string(raw), strconv.Quote(key)+":") == 1 }
		for _, scope := range person {
			assert.True(t, has("account.apps.scope."+scope), "a default line for %s in %s", scope, language)
		}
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
			// A release is built with the scope of each kind its bundle holds.
			if apigen.OperationName(name) == apigen.BuildReleaseOperation {
				for _, scope := range buildKindScopes {
					usable[scope] = true
				}
			}
		}
	}
	// oauth_settings.write is named by no operation's document: the
	// buildRelease handler asks for it when a bundle holds OAuth settings.
	assert.Contains(t, person, "oauth_settings.write", "a person's token can build a release with OAuth settings")
	for _, scope := range person {
		assert.Contains(t, declared, scope)
		assert.True(t, usable[scope], "%s is named by no operation that takes a person's token", scope)
	}
	assert.Len(t, person, len(usable))
}

// The scopes of the operations that answer with a credential, or take one,
// are never remembered by a consent; each is one such an operation names,
// and the list is not empty while such operations exist.
func TestSecretScopes(t *testing.T) {
	scopes, err := SecretScopes()
	require.NoError(t, err)
	assert.Contains(t, scopes, "application.write", "publishApplication answers with a client secret")
	assert.Contains(t, scopes, "role_assignment.create", "createInvitation answers with an invitation link")
	assert.Contains(t, scopes, "user.set_password", "setUserPassword takes a password")
	assert.Contains(t, scopes, "variable.write", "setVariables takes a secret variable's value")
	assert.NotContains(t, scopes, "user.read")
}

// An operation that takes a person's token lists auth.scope_insufficient
// among its errors, under the status the server answers it with: the security
// handler answers it when the token lacks a scope the operation names. gen_openapi_errors cannot see which operations
// take one, so every other bearer operation is marked, `x-zitadel-plane: app`
// or `x-zitadel-secret-only`, and lists none; this ties both to the server's
// list.
func TestPersonOperationsListScopeInsufficient(t *testing.T) {
	t.Parallel()
	type reference struct {
		Ref string `json:"$ref"`
	}
	var document struct {
		Paths      map[string]map[string]json.RawMessage `json:"paths"`
		Components struct {
			Responses map[string]struct {
				Content map[string]struct {
					Schema struct {
						Ref   string      `json:"$ref"`
						OneOf []reference `json:"oneOf"`
					} `json:"schema"`
				} `json:"content"`
			} `json:"responses"`
		} `json:"components"`
	}
	require.NoError(t, json.NewDecoder(openapibundled.Reader()).Decode(&document))
	checked := 0
	for _, item := range document.Paths {
		for _, raw := range item {
			var operation struct {
				OperationID string                `json:"operationId"`
				Plane       string                `json:"x-zitadel-plane"`
				SecretOnly  bool                  `json:"x-zitadel-secret-only"`
				PlatformOf  string                `json:"x-zitadel-platform-of"`
				Security    []map[string][]string `json:"security"`
				Responses   map[string]reference  `json:"responses"`
			}
			// A /platform twin is served by its project operation.
			if json.Unmarshal(raw, &operation) != nil || operation.OperationID == "" || operation.PlatformOf != "" {
				continue
			}
			if !slices.ContainsFunc(operation.Security, func(requirement map[string][]string) bool {
				_, ok := requirement["oauth2"]
				return ok
			}) {
				continue
			}
			checked++
			_, admitted := personOperation(operation.OperationID)
			marked := operation.Plane == "app" || operation.SecretOnly
			assert.NotEqual(t, admitted, marked,
				"%s: takes a person's token %v, marked app or secret-only %v; exactly one holds", operation.OperationID, admitted, marked)
			scopeInsufficient := reference{Ref: "#/components/schemas/auth-scope_insufficient"}
			listed := false
			for _, response := range operation.Responses {
				name := strings.TrimPrefix(response.Ref, "#/components/responses/")
				schema := document.Components.Responses[name].Content["application/json"].Schema
				if schema.Ref == scopeInsufficient.Ref || slices.Contains(schema.OneOf, scopeInsufficient) {
					listed = true
				}
			}
			assert.Equal(t, admitted, listed, "%s: takes a person's token %v, lists auth.scope_insufficient %v", operation.OperationID, admitted, listed)
		}
	}
	assert.NotZero(t, checked, "the check reached no operation")
}

// TestAssertionScopesLeaveOutWhoRunsTheDeployment pins ADR 098 §3: a token
// issued on an identity assertion reads no platform admins, though a
// person's token may.
func TestAssertionScopesLeaveOutWhoRunsTheDeployment(t *testing.T) {
	t.Parallel()
	person, err := PersonScopes()
	require.NoError(t, err)
	assert.Contains(t, person, "platform.read")
	asserted, err := AssertionScopes()
	require.NoError(t, err)
	assert.NotContains(t, asserted, "platform.read")
	assert.NotEmpty(t, asserted)
}
