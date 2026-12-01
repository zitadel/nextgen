package api

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apigen "github.com/zitadel/nextgen/internal/api/generated"
)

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
