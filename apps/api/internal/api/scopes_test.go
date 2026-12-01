package api

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
