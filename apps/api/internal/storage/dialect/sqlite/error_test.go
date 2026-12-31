package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestWrapError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "nil", err: nil, want: nil},
		{name: "no rows", err: sql.ErrNoRows, want: new(database.NoRowFoundError)},
		{name: "too many rows", err: errTooManyRows, want: new(database.MultipleRowsFoundError)},
		{name: "unknown", err: errors.New("boom"), want: new(database.UnknownError)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := wrapError(tt.err)
			if tt.want == nil {
				assert.NoError(t, got)
				return
			}
			require.Error(t, got)
			assert.ErrorIs(t, got, tt.want)
		})
	}
}

func TestWrapErrorConstraintMapping(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "constraints.db")
	pool, err := Config{Path: path}.Connect(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close(context.Background()) })
	require.NoError(t, pool.Migrate(ctx))

	p := pool.(*Pool)
	require.NoError(t, p.CreateProject(ctx, &domain.Project{ID: "proj-1", Name: "one", Origins: []domain.Origin{}}))

	t.Run("primary key maps to UniqueError", func(t *testing.T) {
		err := p.CreateProject(ctx, &domain.Project{ID: "proj-1", Name: "dup", Origins: []domain.Origin{}})
		require.Error(t, err)
		assert.ErrorIs(t, err, new(database.UniqueError))
	})

	t.Run("foreign key maps to ForeignKeyError", func(t *testing.T) {
		err := p.CreateTeam(ctx, &domain.Team{ProjectID: "missing", ID: "team-1", Name: "t"})
		require.Error(t, err)
		assert.ErrorIs(t, err, new(database.ForeignKeyError))
	})
}

// The origin is the statement that failed: not wrapError, nor a helper that was
// handed the query.
func TestWrapErrorOriginIsTheStatement(t *testing.T) {
	errreport.EnableLocation(true)
	t.Cleanup(func() { errreport.EnableLocation(false) })
	p := connectUnmigrated(t)

	for want, err := range map[string]error{
		"TestWrapErrorOriginIsTheStatement": wrapError(sql.ErrNoRows),
		"DeleteSSOCallback":                 p.DeleteSSOCallback(t.Context(), "proj", "id", "check"),
		"Complete":                          errorOf(p.Complete(t.Context(), "id", "token")),
	} {
		location := domain.ErrInternal(err).ReportLocation()
		require.NotNil(t, location, want)
		assert.Contains(t, location.FunctionName, want)
	}
}

func errorOf(_ any, err error) error { return err }

func connectUnmigrated(t *testing.T) *Pool {
	t.Helper()
	pool, err := Config{Path: filepath.Join(t.TempDir(), "unmigrated.db")}.Connect(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close(context.Background()) })
	return pool.(*Pool)
}

// SQLite names what failed only in its text: the schema's names are kept, the
// stored values never are.
func TestWrapErrorKeepsSchemaNames(t *testing.T) {
	p := connectUnmigrated(t)
	_, err := p.sqlDB.ExecContext(t.Context(), `CREATE TABLE users(
		project TEXT, email TEXT, name TEXT NOT NULL, age INT, CONSTRAINT adult CHECK (age >= 18), UNIQUE (project, email));
		CREATE UNIQUE INDEX uq_lower_name ON users(lower(name));
		INSERT INTO users VALUES ('p', 'alice', 'Alice', 20)`)
	require.NoError(t, err)

	for _, tc := range []struct{ query, want string }{
		{`INSERT INTO users VALUES ('p', 'alice', 'Other', 20)`, `integrity violation of type "unique" on "users" (constraint: "users.project, users.email"): sqlite_code=2067`},
		{`INSERT INTO users VALUES ('p', 'bob', 'Alice', 20)`, `integrity violation of type "unique" on "" (constraint: "uq_lower_name"): sqlite_code=2067`},
		{`INSERT INTO users VALUES ('p', 'bob', NULL, 20)`, `integrity violation of type "not null" on "users" (constraint: "users.name"): sqlite_code=1299`},
		{`INSERT INTO users VALUES ('p', 'bob', 'Bob', 3)`, `integrity violation of type "check" on "" (constraint: "adult"): sqlite_code=275`},
		{`SELECT 1 FROM projects`, `unknown database error: cause=no such table: projects`},
		{`SELECT nickname FROM users`, `unknown database error: cause=no such column: nickname`},
		{`SELECT 'alice' FROM`, `unknown database error: cause=Generic error (SQLITE_ERROR) (1)`},
	} {
		_, err := p.sqlDB.ExecContext(t.Context(), tc.query)
		assert.EqualError(t, wrapError(err), tc.want)
	}

	require.NoError(t, p.sqlDB.Close())
	_, err = p.sqlDB.ExecContext(t.Context(), `SELECT 1`)
	assert.EqualError(t, wrapError(err), "unknown database error: cause=sql: database is closed")
}
