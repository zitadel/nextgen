package migration

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEnableCockroachSQLCommenterStmt(t *testing.T) {
	require.Equal(t, "SET CLUSTER SETTING sql.sqlcommenter.enabled = true", enableCockroachSQLCommenterStmt)
}

type execRecorder struct {
	query string
	err   error
}

func (e *execRecorder) ExecContext(_ context.Context, query string, _ ...any) (sql.Result, error) {
	e.query = query
	return nil, e.err
}

func TestEnableCockroachSQLCommenterUsesTheClusterSetting(t *testing.T) {
	db := &execRecorder{}
	require.NoError(t, enableCockroachSQLCommenter(t.Context(), db))
	require.Equal(t, enableCockroachSQLCommenterStmt, db.query)

	db.err = errors.New("permission denied")
	err := enableCockroachSQLCommenter(t.Context(), db)
	require.ErrorContains(t, err, "enable sql.sqlcommenter")
	require.ErrorContains(t, err, "permission denied")
}
