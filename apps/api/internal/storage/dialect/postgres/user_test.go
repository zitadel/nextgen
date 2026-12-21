//go:build postgres_integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// The users read embeds team memberships as JSON, which the pool's UTC scan
// location never sees: off a UTC session the timestamps must still come back
// in UTC, as the wire contract needs. Equal alone would pass on any offset,
// so the location and the encoding are checked.
func TestUserStatements_embeddedTeamsUTCOffUTCSession(t *testing.T) {
	ctx := t.Context()
	suffix := uniqueSuffix(t)
	projectID, schemaURL := "proj-user-tz-"+suffix, "https://schemas.test/users/"+suffix+".json"
	ensureTestProject(t, projectID)
	require.NoError(t, testPool.CreateJSONSchema(ctx, &domain.JSONSchema{
		ProjectID:  projectID,
		RevisionID: schemaURL,
		Schema:     []byte(`{}`),
	}))
	team := newTestTeam(projectID, "team-tz-"+suffix)
	require.NoError(t, testPool.CreateTeam(ctx, team))
	email, err := domain.NewCreateAttribute("email", "tz-"+suffix+"@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	user := &domain.CreateUser{
		ProjectID:               projectID,
		SchemaURL:               schemaURL,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*email},
	}
	require.NoError(t, testPool.CreateUser(ctx, user))

	config, err := pgxpool.ParseConfig(testPool.pool.Config().ConnString())
	require.NoError(t, err)
	config.ConnConfig.RuntimeParams["timezone"] = "America/Los_Angeles"
	pool, err := Config{Config: config}.Connect(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close(context.Background()) })
	stmts := pool.(*Pool).Statements()

	filter := database.And(
		database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserFieldID), user.ID),
	)
	opts := service.UserQueryOptions{IncludeTeams: true}

	got, err := stmts.GetUser(ctx, filter, opts)
	require.NoError(t, err)
	list, err := stmts.ListUsers(service.WithAuthzListUnrestricted(ctx), &database.ListOptions[domain.UserField]{Filter: filter}, opts)
	require.NoError(t, err)
	require.Len(t, list.Items, 1)

	for name, u := range map[string]*domain.User{"GetUser": got, "ListUsers": list.Items[0]} {
		t.Run(name, func(t *testing.T) {
			require.Len(t, u.Teams, 1)
			membership := u.Teams[0]
			assert.Equal(t, team.ID, membership.TeamID)
			for field, ts := range map[string]time.Time{"created_at": membership.CreatedAt, "updated_at": membership.UpdatedAt} {
				assert.False(t, ts.IsZero(), field)
				assert.Equal(t, time.UTC, ts.Location(), field)
				assert.Equal(t, "Z", ts.Format("Z07:00"), field)
			}
		})
	}
}
