//go:build postgres_integration || sqlite_integration

package integration_test

import "github.com/zitadel/nextgen/internal/domain"

// rawHash reads the hash h holds, through the storage layer's own way out
// ([domain.Hashed.Value]), for a test that checks what was stored.
func rawHash(h domain.Hashed) string {
	v, _ := h.Value()
	return v.(string)
}
