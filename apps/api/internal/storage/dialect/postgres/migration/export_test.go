//go:build postgres_integration

package migration

import (
	"database/sql"
	"testing"

	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// NewThrowawayDB opens a database of the test's own with the provider that
// migrates it, for a test that opens the dialect.
func NewThrowawayDB(t *testing.T) (*sql.DB, *goose.Provider) {
	t.Helper()
	db := roundTripDB(t)
	require.NoError(t, createSchema(t.Context(), db, migrationSessionLocker{}))
	p, err := newProvider(db)
	require.NoError(t, err)
	return db, p
}
