//go:build sqlite_integration

package sqlite

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The list of a user's links seeks the links by project and user. Each link's
// connection name is one seek into the newest revision through the unique
// index, never a scan of the connection's revisions.
func TestListIDPIdentityLinks_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}, prefixes: []string{idpIdentityLinkNamedQuery}}
	filter := database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), "proj-plan"),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), "user-plan"),
	)
	_, err := newIDPIdentityLinkStatements(rec).ListIDPIdentityLinks(t.Context(), &database.ListOptions[domain.IDPIdentityLinkField]{Filter: filter})
	require.NoError(t, err)

	plan := explainQueryPlan(t, rec.last(t))
	assert.Contains(t, plan, "SEARCH l USING INDEX idx_idp_identity_links_project_user (project_id=? AND user_id=?)")
	assert.Contains(t, plan, "SEARCH r USING INDEX uq_idp_connection_revisions_connection_created_at (project_id=? AND connection_id=?)")
}
