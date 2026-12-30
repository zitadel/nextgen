//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The API recovers a panic per request and keeps serving, so a transaction
// whose callback panics must leave nothing behind, and the panic must still
// reach the caller.
func TestTransaction_RollsBackWhenCallbackPanics(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := uniqueProjectID(t)
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), projectID) })

		require.PanicsWithValue(t, "callback panicked", func() {
			_ = d.pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
				// require would exit the goroutine here, which commits the transaction.
				if err := tx.Statements().CreateProject(ctx, newTestProject(projectID)); !assert.NoError(t, err) {
					return err
				}
				panic("callback panicked")
			})
		})

		_, err := d.stmts.GetProjectByID(t.Context(), projectID)
		_, noRow := errors.AsType[*database.NoRowFoundError](err)
		assert.True(t, noRow, "the project written before the panic is gone, got %v", err)
	})
}
