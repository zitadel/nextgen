//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// OmitAttributes reads the user's row alone: a credential check asks only
// whether the person is active, and a cell's role on the control plane's
// database may not read a profile (D95).
func TestUserStatements_GetUserOmitAttributes(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		id := "user_omit_" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateUser(t.Context(),
			newTestUser(t, projectID, schemaURL, id, id+"@example.com", "Omitted")))
		t.Cleanup(func() { _ = d.stmts.DeleteUserByID(context.Background(), projectID, id) })

		filter := database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserFieldID), id),
		)
		full, err := d.stmts.GetUser(t.Context(), filter, service.UserQueryOptions{})
		require.NoError(t, err)
		assert.NotEmpty(t, full.Attributes, "the default read carries the attributes")

		bare, err := d.stmts.GetUser(t.Context(), filter, service.UserQueryOptions{OmitAttributes: true})
		require.NoError(t, err)
		assert.Equal(t, id, bare.ID)
		assert.Equal(t, full.SchemaURL, bare.SchemaURL)
		assert.Empty(t, bare.Attributes)
	})
}
