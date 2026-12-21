// Package domaintest builds domain values for tests that domain itself keeps
// out of reach of production code. Import it from _test.go files only.
package domaintest

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// Hashed is the stored hash encoded as the storage layer reads one back
// ([domain.Hashed.Scan]). It is how a test builds a [domain.Hashed] from a
// literal, since domain has no constructor that wraps an arbitrary string.
func Hashed(t testing.TB, encoded string) domain.Hashed {
	t.Helper()
	var h domain.Hashed
	require.NoError(t, h.Scan(encoded))
	return h
}

// RawHash is the hash h holds, read the way the storage layer writes it
// ([domain.Hashed.Value]), for a test that checks what was stored.
func RawHash(t testing.TB, h domain.Hashed) string {
	t.Helper()
	v, err := h.Value()
	require.NoError(t, err)
	s, ok := v.(string)
	require.True(t, ok, "a Hashed binds as a string")
	return s
}
