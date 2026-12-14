//go:build sqlite_integration

package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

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
				rec := &queryRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}, prefixes: []string{"SELECT " + userColumns}}
				// Unrestricted, as the login lookups run.
				ctx := service.WithAuthzListUnrestricted(t.Context())
				require.NoError(t, read.run(ctx, newUserStatements(rec)))
				plan := explainQueryPlan(t, rec.last(t))

				assert.Contains(t, plan, "SEARCH users USING INDEX sqlite_autoindex_users_1 (project_id=? AND id=?)")
				assert.Contains(t, plan, tt.unique)
			})
		}
	}
}
