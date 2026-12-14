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

// identityLinkRecordingExecutor keeps the list query a link list compiles, so
// the test explains the real statement. It embeds db for the same reason
// recordingExecutor does: the statement runs on the pool.
type identityLinkRecordingExecutor struct {
	db
	query string
	args  []any
}

func (r *identityLinkRecordingExecutor) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.HasPrefix(query, idpIdentityLinkQuery) || strings.HasPrefix(query, idpIdentityLinkNamedQuery) {
		r.query, r.args = query, args
	}
	return r.db.Query(ctx, query, args...)
}

// Both lists of a user's links must seek the links by project and user. Only
// the named one reads the connection's revisions, and it does so with seeks
// through the unique index, never a scan.
func TestListIDPIdentityLinks_Plan(t *testing.T) {
	seek := "SEARCH l USING INDEX idx_idp_identity_links_project_user (project_id=? AND user_id=?)"
	for _, tt := range []struct {
		name string
		list func(idpIdentityLinkStatements) func(context.Context, *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error)
		plan []string
	}{
		{
			name: "without names",
			list: func(s idpIdentityLinkStatements) func(context.Context, *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
				return s.ListIDPIdentityLinks
			},
			plan: []string{seek},
		},
		{
			name: "with names",
			list: func(s idpIdentityLinkStatements) func(context.Context, *database.ListOptions[domain.IDPIdentityLinkField]) (*database.ListResult[*domain.IDPIdentityLink], error) {
				return s.ListNamedIDPIdentityLinks
			},
			plan: []string{
				seek,
				"SEARCH r USING INDEX uq_idp_connection_revisions_connection_created_at (project_id=? AND connection_id=?)",
				"CORRELATED SCALAR SUBQUERY 1",
				"SEARCH newer USING COVERING INDEX uq_idp_connection_revisions_connection_created_at (project_id=? AND connection_id=? AND created_at>?)",
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := &identityLinkRecordingExecutor{db: db{sqlDB: testPool.sqlDB}}
			filter := database.And(
				database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), "proj-plan"),
				database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), "user-plan"),
			)
			_, err := tt.list(newIDPIdentityLinkStatements(rec))(t.Context(), &database.ListOptions[domain.IDPIdentityLinkField]{Filter: filter})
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
			assert.Equal(t, tt.plan, plan)
		})
	}
}

// A sign-in reads one link by its provider pair and an unlink by its user and
// id. Both seek the link and nothing else.
func TestGetIDPIdentityLink_Plan(t *testing.T) {
	for _, tt := range []struct {
		name   string
		filter database.Filter[domain.IDPIdentityLinkField]
		plan   []string
	}{
		{
			name: "by provider pair",
			filter: database.And(
				database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), "proj-plan"),
				database.Equal(database.Col(domain.IDPIdentityLinkFieldConnectionID), "conn-plan"),
				database.Equal(database.Col(domain.IDPIdentityLinkFieldSubject), "subject-plan"),
			),
			plan: []string{"SEARCH l USING INDEX uq_idp_identity_links_connection_subject (project_id=? AND connection_id=? AND subject=?)"},
		},
		{
			name: "by user and id",
			filter: database.And(
				database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), "proj-plan"),
				database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), "user-plan"),
				database.Equal(database.Col(domain.IDPIdentityLinkFieldID), "link-plan"),
			),
			plan: []string{"SEARCH l USING INDEX sqlite_autoindex_idp_identity_links_1 (project_id=? AND id=?)"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := &identityLinkRecordingExecutor{db: db{sqlDB: testPool.sqlDB}}
			_, err := newIDPIdentityLinkStatements(rec).GetIDPIdentityLink(t.Context(), tt.filter)
			require.Error(t, err, "nothing is stored, only the statement is wanted")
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
			assert.Equal(t, tt.plan, plan)
		})
	}
}
