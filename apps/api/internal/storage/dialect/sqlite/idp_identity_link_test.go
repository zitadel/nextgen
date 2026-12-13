//go:build sqlite_integration

package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// identityLinkRecordingExecutor keeps the list query ListIDPIdentityLinks
// compiles, so the test explains the real statement. It embeds db for the same
// reason recordingExecutor does: the statement runs on the pool.
type identityLinkRecordingExecutor struct {
	db
	query string
	args  []any
}

func (r *identityLinkRecordingExecutor) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.HasPrefix(query, idpIdentityLinkQuery) {
		r.query, r.args = query, args
	}
	return r.db.Query(ctx, query, args...)
}

// The list of a user's links must seek the links by project and user, and
// the connection name must come from one seek into the newest revision through
// the unique index, never a scan of the connection's revisions. The name adds
// its column to the select list only, so this plan is the one the email column
// did not change.
func TestListIDPIdentityLinks_Plan(t *testing.T) {
	rec := &identityLinkRecordingExecutor{db: db{sqlDB: testPool.sqlDB}}
	filter := database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), "proj-plan"),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), "user-plan"),
	)
	_, err := newIDPIdentityLinkStatements(rec).ListIDPIdentityLinks(t.Context(), &database.ListOptions[domain.IDPIdentityLinkField]{Filter: filter})
	require.NoError(t, err)
	require.NotEmpty(t, rec.query)

	rows, err := testPool.sqlDB.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+rec.query, rec.args...)
	require.NoError(t, err)
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		require.NoError(t, rows.Scan(&id, &parent, &unused, &detail))
		plan = append(plan, detail)
	}
	require.NoError(t, rows.Err())
	assert.Contains(t, plan, "SEARCH l USING INDEX idx_idp_identity_links_project_user (project_id=? AND user_id=?)")
	assert.Contains(t, plan, "SEARCH r USING INDEX uq_idp_connection_revisions_connection_created_at (project_id=? AND connection_id=?)")
	assert.Contains(t, plan, "SEARCH newer USING COVERING INDEX uq_idp_connection_revisions_connection_created_at (project_id=? AND connection_id=? AND created_at>?)")
}
