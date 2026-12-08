//go:build postgres_integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// TestCellReadContract runs every read a cell makes on the control plane's
// database as cell.ContractRole, granted by the control plane's migrate
// (D95): the cell's own queries and each statement of its credential and
// access checks run without a permission error, and what the contract
// leaves out (profiles, password hashes, sealed keys, writes) is refused.
// A check that starts to read another table fails here until the table is
// added to cell.ReadContract.
func TestCellReadContract(t *testing.T) {
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, testDSN)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close(context.Background()) })

	// The role is the cluster's, as it is in production, where an operator
	// creates it once: a database's migrate only grants it.
	if _, err := admin.Exec(ctx, `DO $$ BEGIN
		IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '`+cell.ContractRole+`') THEN
			CREATE ROLE `+cell.ContractRole+` NOLOGIN;
		END IF;
	END $$`); err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "42501" {
			t.Skipf("the test database's login may not create roles: %v", err)
		}
		require.NoError(t, err)
	}
	require.NoError(t, cell.New(cell.Config{Cells: []string{"eu1"}, Directory: testDSN}).Migrate(ctx))

	for _, table := range cell.ReadContract {
		var exists bool
		require.NoError(t, admin.QueryRow(ctx, `SELECT to_regclass('zitadel_nextgen.' || $1) IS NOT NULL`, table).Scan(&exists))
		assert.True(t, exists, "the contract names %s, which is no table", table)
	}

	// A person of a project, with a profile the contract keeps from cells.
	projectID := uniqueProjectID(t)
	require.NoError(t, testPool.CreateProject(ctx, newTestProject(projectID)))
	t.Cleanup(func() { _, _ = testPool.DeleteProjectByID(context.Background(), projectID) })
	schemaURL := "https://example.com/schemas/cell-contract"
	require.NoError(t, testPool.CreateJSONSchema(ctx, &domain.JSONSchema{ProjectID: projectID, URL: schemaURL, Schema: []byte(`{"type":"object"}`)}))
	email, err := domain.NewCreateAttribute("email", "contract@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	person := &domain.CreateUser{ProjectID: projectID, SchemaURL: schemaURL, Attributes: []domain.CreateAttribute{*email}}
	require.NoError(t, testPool.CreateUser(ctx, person))

	pcfg, err := cell.PlatformPoolConfig(testDSN, 2, cell.ContractRole)
	require.NoError(t, err)
	connected, err := (Config{Config: pcfg}).Connect(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = connected.Close(context.Background()) })
	asCell := connected.(*Pool)
	stmts := asCell.Statements()

	var current string
	require.NoError(t, asCell.pool.QueryRow(ctx, `SELECT current_user`).Scan(&current))
	require.Equal(t, cell.ContractRole, current, "a cell's connection takes the role")

	t.Run("the cell's own queries", func(t *testing.T) {
		for _, q := range cell.ContractQueries(projectID) {
			rows, err := asCell.pool.Query(ctx, q.SQL, q.Args...)
			if err == nil {
				rows.Close()
				err = rows.Err()
			}
			assert.NoError(t, err, q.Name)
		}
	})

	t.Run("credential checks", func(t *testing.T) {
		_, err := stmts.GetTokenByID(ctx, projectID, "tok_absent")
		assertRead(t, err, "token")
		_, err = stmts.ListSigningKeys(ctx, database.Equal(database.Col(domain.SigningKeyFieldProjectID), projectID))
		assertRead(t, err, "signing keys")
		_, err = stmts.GetSessionByID(ctx, projectID, "sess_absent")
		assertRead(t, err, "session")
		_, err = stmts.GetRefreshGrant(ctx, projectID, "rg_absent")
		assertRead(t, err, "refresh grant")
		user, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserFieldID), person.ID),
			database.Equal(database.Col(domain.UserFieldStatus), domain.UserStatusActive.String()),
		), service.UserQueryOptions{OmitAttributes: true})
		require.NoError(t, err, "whether the person is active")
		assert.Equal(t, person.ID, user.ID)
	})

	t.Run("access checks", func(t *testing.T) {
		catalogID, err := stmts.ActiveSystemCatalogID(ctx)
		assertRead(t, err, "active catalog")
		params := domain.AuthzCheckParams{
			CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
			PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: person.ID,
			ObjectType: "project", Relation: "read", PlatformProjectID: projectID,
		}
		_, _, err = stmts.CheckAuthz(ctx, params)
		assertRead(t, err, "check")
		_, err = stmts.CheckAuthzProjects(ctx, params, []string{projectID, "proj_absent"})
		assertRead(t, err, "batch check")
		lister, ok := stmts.(service.AuthzGrantScopesLister)
		require.True(t, ok)
		_, err = lister.ListAuthzGrantScopes(ctx, params)
		assertRead(t, err, "grant scopes")
		_, err = stmts.CheckPlatformOperator(ctx, params.PlatformCheckParams())
		assertRead(t, err, "platform operator")
	})

	t.Run("the rest is refused", func(t *testing.T) {
		for _, sql := range []string{
			`SELECT 1 FROM zitadel_nextgen.user_attributes LIMIT 1`,
			`SELECT 1 FROM zitadel_nextgen.user_passwords LIMIT 1`,
			`SELECT 1 FROM zitadel_nextgen.encryption_keys LIMIT 1`,
			`SELECT 1 FROM zitadel_nextgen.invitations LIMIT 1`,
			`SELECT 1 FROM cp_read_v1.users LIMIT 1`,
			`UPDATE zitadel_nextgen.tokens SET expires_at = expires_at WHERE false`,
		} {
			_, err := asCell.pool.Exec(ctx, sql)
			assertDenied(t, err, sql)
		}
		// A person's profile: the read that hydrates attributes is refused,
		// which is why a check reads the user's row alone.
		_, err := stmts.GetUser(ctx, database.And(
			database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserFieldID), person.ID),
		), service.UserQueryOptions{})
		assertDenied(t, err, "a user with attributes")
	})
}

// assertRead fails on any error but a missing row: the statement ran, with
// the role's grants, on rows that are not there.
func assertRead(t *testing.T, err error, what string) {
	t.Helper()
	if err == nil {
		return
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return
	}
	if errors.Is(err, domain.ErrSessionNotFound()) {
		return
	}
	t.Errorf("%s: %v", what, err)
}

func assertDenied(t *testing.T, err error, what string) {
	t.Helper()
	if !assert.Error(t, err, what) {
		return
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		assert.Equal(t, "42501", pgErr.Code, what)
		return
	}
	assert.True(t, strings.Contains(err.Error(), "permission denied"), "%s: %v", what, err)
}
