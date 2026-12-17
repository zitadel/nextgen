//go:build sqlite_integration

package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// recordingExecutor keeps the users query ListUsers or GetUser compiles, so
// the test explains the real statement instead of a copy of it. It embeds db, not
// queryExecutor, so BeginTx stays visible and withTransaction still opens a
// transaction. Statements inside a transaction run on the transaction's
// executor and are not recorded. ListUsers runs none.
type recordingExecutor struct {
	db
	query string
	args  []any
}

func (r *recordingExecutor) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, userQuery) {
		r.query, r.args = query, args
	}
	return r.db.Query(ctx, query, args...)
}

// The unique attribute lookup must seek users by primary key from the
// unique index match (#2377). A plan that walks the project's users and probes
// their attributes per row is quadratic in the number of users. SQLite plans
// do not depend on statistics, so an empty database shows the production plan.
// GetUser builds its own statement (attributes inline), and it is the one the
// login and SSO identifier lookups run, so both reads are explained.
func TestListUsers_UniqueAttributeLookupPlan(t *testing.T) {
	projectFilter := database.Equal(database.Col(domain.UserFieldProjectID), "proj-plan")
	for _, tt := range []struct {
		name         string
		filter       database.Filter[domain.UserField]
		uniqueTeamID *string
		unique       string
	}{
		{
			name:   "every scope",
			filter: projectFilter,
			unique: "SEARCH user_attributes USING INDEX idx_user_attributes_unique (project_id=? AND key=? AND value_hash=?)",
		},
		{
			// The identifier step's filter: idx_users_schema_url matches it.
			name: "login shape",
			filter: database.And(
				projectFilter,
				database.Or(
					database.Equal(database.Col(domain.UserFieldSchemaURL), "https://example.com/s1"),
					database.Equal(database.Col(domain.UserFieldSchemaURL), "https://example.com/s2"),
				),
			),
			unique: "SEARCH user_attributes USING INDEX idx_user_attributes_unique (project_id=? AND key=? AND value_hash=?)",
		},
		{
			name:         "project scope",
			filter:       projectFilter,
			uniqueTeamID: new(""),
			unique:       "SEARCH user_attributes USING INDEX idx_user_attributes_unique (project_id=? AND key=? AND value_hash=? AND unique_team_id=?)",
		},
	} {
		opts := service.UserQueryOptions{
			Attributes:           []domain.Attribute{{Key: "email", Value: "alice@example.com"}},
			UniqueAttributesOnly: true,
			UniqueTeamID:         tt.uniqueTeamID,
		}
		for _, read := range []struct {
			name string
			run  func(ctx context.Context, us userStatements) error
		}{
			{"ListUsers", func(ctx context.Context, us userStatements) error {
				_, err := us.ListUsers(ctx, &database.ListOptions[domain.UserField]{Filter: tt.filter}, opts)
				return err
			}},
			{"GetUser", func(ctx context.Context, us userStatements) error {
				_, err := us.GetUser(ctx, tt.filter, opts)
				if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
					return nil
				}
				return err
			}},
		} {
			t.Run(tt.name+"/"+read.name, func(t *testing.T) {
				rec := &recordingExecutor{db: db{sqlDB: testPool.sqlDB}}
				// Unrestricted, as the login lookups run.
				ctx := service.WithAuthzListUnrestricted(t.Context())
				require.NoError(t, read.run(ctx, newUserStatements(rec)))
				require.NotEmpty(t, rec.query)
				explainUniqueLookup(t, rec, tt.unique)
			})
		}
	}
}

func explainUniqueLookup(t *testing.T, rec *recordingExecutor, unique string) {
	t.Helper()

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

	assert.Contains(t, plan, "SEARCH users USING INDEX sqlite_autoindex_users_1 (project_id=? AND id=?)")
	assert.Contains(t, plan, unique)
}

// The login groups must probe each credential table by its (project_id,
// user_id) index prefix, once per user, and read the attribute by its primary
// key; a scan of a credential table per user would be quadratic.
func TestListUserLoginGroups_Plan(t *testing.T) {
	rows, err := testPool.sqlDB.QueryContext(t.Context(), "EXPLAIN QUERY PLAN "+userLoginGroupsStmt, `{"person":"email"}`, "proj-plan")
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

	assert.Contains(t, plan, "SEARCH js USING INDEX idx_json_schemas_object_type_revision (project_id=? AND object_type>?)")
	assert.Contains(t, plan, "SEARCH u USING INDEX idx_users_schema_url (project_id=? AND schema_url=?)")
	assert.Contains(t, plan, "SEARCH a USING INDEX sqlite_autoindex_user_attributes_1 (project_id=? AND user_id=? AND key=?)")
	assert.True(t, slices.ContainsFunc(plan, func(detail string) bool {
		return strings.HasPrefix(detail, "SEARCH c USING") && strings.Contains(detail, "(project_id=? AND id=?)")
	}), "the connection of a link must be read by its primary key; plan: %v", plan)
	for _, alias := range []string{"p", "k", "l"} {
		assert.True(t, slices.ContainsFunc(plan, func(detail string) bool {
			return strings.HasPrefix(detail, "SEARCH "+alias+" USING") && strings.Contains(detail, "(project_id=? AND user_id=?")
		}), "credential probe %s must seek by project_id and user_id; plan: %v", alias, plan)
	}
}
