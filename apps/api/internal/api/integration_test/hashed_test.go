//go:build postgres_integration || sqlite_integration

package integration_test

import "github.com/zitadel/nextgen/internal/domain"

// rawHash reads the hash h holds, through the storage layer's own way out
// ([domain.Hashed.Value]), for a test that checks what was stored.
func rawHash(h domain.Hashed) string {
	v, _ := h.Value()
	return v.(string)
}

// hashFixture is a stored hash h as the storage layer reads one back
// ([domain.Hashed.Scan]): the way a test builds a Hashed from a literal,
// since domain has no constructor that wraps an arbitrary string.
func hashFixture(h string) domain.Hashed {
	var out domain.Hashed
	if err := out.Scan(h); err != nil {
		panic(err)
	}
	return out
}
