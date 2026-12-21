//go:build sqlite_integration

package platform

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/dbtest"
)

// TestCheckRootSQLite holds the start-up check of the root account (ADR 098
// §2): it passes only for a user of the platform project.
func TestCheckRootSQLite(t *testing.T) {
	ctx := t.Context()

	dbPool, stop, err := dbtest.SQLite(ctx)
	require.NoError(t, err)
	t.Cleanup(stop)
	pool := service.NewPool(dbPool)
	stmts := pool.Statements()

	const platform, other = "proj_root_platform", "proj_root_other"
	const schemaURL = "https://example.com/schemas/root"
	for _, project := range []string{platform, other} {
		require.NoError(t, stmts.CreateProject(ctx, &domain.Project{ID: project, Name: project, Origins: []domain.Origin{}}))
		require.NoError(t, stmts.CreateJSONSchema(ctx, &domain.JSONSchema{ProjectID: project, RevisionID: schemaURL, Schema: []byte(`{"type":"object"}`)}))
	}
	name, err := domain.NewCreateAttribute("name", "root", domain.AttributeUniquenessUnspecified)
	require.NoError(t, err)
	require.NoError(t, stmts.CreateUser(ctx, &domain.CreateUser{
		ProjectID: platform, SchemaURL: schemaURL, ID: "user_root",
		Attributes: []domain.CreateAttribute{*name},
	}))
	require.NoError(t, stmts.CreateUser(ctx, &domain.CreateUser{
		ProjectID: other, SchemaURL: schemaURL, ID: "user_elsewhere",
		Attributes: []domain.CreateAttribute{*name},
	}))

	require.NoError(t, CheckRoot(ctx, pool, domain.RootAccount{ProjectID: platform, UserID: "user_root"}))
	require.NoError(t, CheckRoot(ctx, pool, domain.RootAccount{}), "a deployment without one")
	require.ErrorContains(t, CheckRoot(ctx, pool, domain.RootAccount{ProjectID: platform, UserID: "user_nobody"}),
		`platform.root_user_id "user_nobody" is not a user of the platform project`)
	require.ErrorContains(t, CheckRoot(ctx, pool, domain.RootAccount{ProjectID: platform, UserID: "user_elsewhere"}),
		"is not a user of the platform project", "a user of another project")
}
