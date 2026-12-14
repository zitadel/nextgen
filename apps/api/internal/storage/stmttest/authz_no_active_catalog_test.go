//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// A check that leaves CatalogID empty reads the active system catalog inside
// the statement. With no active system catalog it denies without an error:
// the catalog subquery yields no row, so no assignment or edge matches. The
// foothold does not read the catalog and is unchanged.
//
// It retires the system catalog for the whole database, so it runs alone and
// puts the catalog back before any other test resumes. forEachDialectAlone
// only keeps it apart from this package's tests: on a database that other
// packages share (ZITADEL_TEST_POSTGRES_URL) their authz checks would deny
// while it runs, so the Postgres arm skips there. CI starts a container per
// package and runs it.
func TestAuthzResolver_NoActiveCatalogDenies(t *testing.T) {
	forEachDialectAlone(t, func(t *testing.T, d dialect) {
		if d.name == "postgres" && os.Getenv("ZITADEL_TEST_POSTGRES_URL") != "" {
			t.Skip("retires the system catalog, which other packages sharing ZITADEL_TEST_POSTGRES_URL read concurrently")
		}
		ctx := t.Context()
		g := seedForeignTeamGrant(t, d.stmts, true)
		platform, schemaURL := ensureUserTestProject(t, d.stmts)
		operator := newPrincipalUser(t, d.stmts, platform, schemaURL, "user_op_nocat_"+uniqueSuffix(t))
		require.NoError(t, d.stmts.CreateAuthzAssignment(ctx, domain.NewPlatformOperatorAssignment(platform, operator)))
		listed := "user_nocat_" + uniqueSuffix(t)
		require.NoError(t, d.stmts.UpsertResourceScope(ctx, domain.NewUserResourceScope(g.customer, listed)))

		params := g.checkParams("project", "viewer")
		params.CatalogID = ""
		operatorParams := domain.AuthzPlatformCheckParams{
			PlatformProjectID: platform,
			UserID:            operator,
			ObjectType:        "project",
			Relation:          "viewer",
		}
		listParams := domain.AuthzListObjectsParams{AuthzCheckParams: params, ResourceKind: domain.ResourceKindUser}
		listParams.PrincipalHomeProjectID = platform
		listParams.PlatformProjectID = platform
		listParams.PrincipalID = operator

		// With the catalog active, the same params allow: the denial below
		// comes from the missing catalog, not from the fixture.
		allowed, foothold, _, err := d.stmts.CheckAuthz(ctx, params)
		require.NoError(t, err)
		require.True(t, allowed)
		require.True(t, foothold)
		opCheckAllowed, opCheckFoothold, opCheckIsOp, err := d.stmts.CheckAuthz(ctx, listParams.AuthzCheckParams)
		require.NoError(t, err)
		require.False(t, opCheckAllowed)
		require.False(t, opCheckFoothold)
		require.True(t, opCheckIsOp)
		isOperator, err := d.stmts.CheckPlatformOperator(ctx, operatorParams)
		require.NoError(t, err)
		require.True(t, isOperator)
		ids, err := d.stmts.ListAuthzObjectIDs(ctx, listParams)
		require.NoError(t, err)
		require.Contains(t, ids, listed)

		require.NoError(t, d.setCatalogStatus(ctx, domain.SystemCatalogID, domain.AuthzCatalogStatusRetired))
		t.Cleanup(func() {
			require.NoError(t, d.setCatalogStatus(context.Background(), domain.SystemCatalogID, domain.AuthzCatalogStatusActive))
		})

		allowed, foothold, _, err = d.stmts.CheckAuthz(ctx, params)
		require.NoError(t, err)
		assert.False(t, allowed)
		assert.True(t, foothold, "the foothold does not read the catalog")

		opCheckAllowed, opCheckFoothold, opCheckIsOp, err = d.stmts.CheckAuthz(ctx, listParams.AuthzCheckParams)
		require.NoError(t, err)
		assert.False(t, opCheckAllowed)
		assert.False(t, opCheckFoothold)
		assert.False(t, opCheckIsOp)

		isOperator, err = d.stmts.CheckPlatformOperator(ctx, operatorParams)
		require.NoError(t, err)
		assert.False(t, isOperator)

		ids, err = d.stmts.ListAuthzObjectIDs(ctx, listParams)
		require.NoError(t, err)
		assert.Empty(t, ids)
	})
}
