//go:build postgres_integration

package postgres

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The named list of a user's links seeks the links by project and user, then
// reads each provider's newest revision through the unique index, never a scan.
func TestListNamedIDPIdentityLinks_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: testPool.pool}
	_, err := newIDPIdentityLinkStatements(rec).ListNamedIDPIdentityLinks(t.Context(), &database.ListOptions[domain.IDPIdentityLinkField]{
		Filter: database.And(
			database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), "proj-plan"),
			database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), "user-plan"),
		),
	})
	require.NoError(t, err)
	plan := strings.Join(explainPlan(t, rec.last(t)), "\n")

	assert.Contains(t, plan, "Index Scan using idx_idp_identity_links_project_user on idp_identity_links l")
	assert.Contains(t, plan, "Index Scan using uq_idp_connection_revisions_connection_created_at on idp_connection_revisions r")
	assert.Contains(t, plan, "Index Only Scan using uq_idp_connection_revisions_connection_created_at on idp_connection_revisions newer")
	assert.NotContains(t, plan, "Seq Scan")
}

// Removing a user's link seeks the link by its user, not the project's links.
func TestDeleteIDPIdentityLink_Plan(t *testing.T) {
	rec := &queryRecorder{queryExecutor: testPool.pool}
	err := newIDPIdentityLinkStatements(rec).DeleteIDPIdentityLink(t.Context(), "proj-plan", "user-plan", "link-plan")
	require.Error(t, err, "nothing is stored, only the statement is wanted")
	plan := strings.Join(explainPlan(t, rec.last(t)), "\n")

	assert.Contains(t, plan, "Index Scan using idx_idp_identity_links_project_user on idp_identity_links")
	assert.Contains(t, plan, "Index Cond: ((project_id = 'proj-plan'::text) AND (user_id = 'user-plan'::text))")
	assert.NotContains(t, plan, "Seq Scan")
}
