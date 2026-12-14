//go:build sqlite_integration

package sqlite

import (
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
		t.Run(tt.name, func(t *testing.T) {
			rec := &queryRecorder{queryExecutor: db{sqlDB: testPool.sqlDB}, prefixes: []string{userQuery}}
			// Unrestricted, as the login lookups run.
			ctx := service.WithAuthzListUnrestricted(t.Context())
			_, err := newUserStatements(rec).ListUsers(ctx,
				&database.ListOptions[domain.UserField]{Filter: tt.filter},
				service.UserQueryOptions{
					Attributes:           []domain.Attribute{{Key: "email", Value: "alice@example.com"}},
					UniqueAttributesOnly: true,
					UniqueTeamID:         tt.uniqueTeamID,
				},
			)
			require.NoError(t, err)
			plan := explainQueryPlan(t, rec.last(t))

			assert.Contains(t, plan, "SEARCH users USING INDEX sqlite_autoindex_users_1 (project_id=? AND id=?)")
			assert.Contains(t, plan, tt.unique)
		})
	}
}
