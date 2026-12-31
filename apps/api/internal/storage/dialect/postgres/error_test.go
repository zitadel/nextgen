package postgres

import (
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
		{
			name: "nil",
			err:  nil,
			want: nil,
		},
		{
			name: "no rows",
			err:  pgx.ErrNoRows,
			want: new(database.NoRowFoundError),
		},
		{
			name: "too many rows",
			err:  pgx.ErrTooManyRows,
			want: new(database.MultipleRowsFoundError),
		},
		{
			name: "unique violation",
			err:  &pgconn.PgError{Code: "23505", TableName: "projects", ConstraintName: "projects_pkey"},
			want: new(database.UniqueError),
		},
		{
			name: "foreign key violation",
			err:  &pgconn.PgError{Code: "23503", TableName: "projects", ConstraintName: "projects_fk"},
			want: new(database.ForeignKeyError),
		},
		{
			name: "unknown error",
			err:  errors.New("driver exploded"),
			want: new(database.UnknownError),
		},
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

// The origin is the statement that called wrapError, not wrapError itself:
// otherwise every storage failure would report the same line.
func TestWrapErrorOriginIsTheCaller(t *testing.T) {
	errreport.EnableLocation(true)
	errreport.EnableStack(true)
	t.Cleanup(func() {
		errreport.EnableLocation(false)
		errreport.EnableStack(false)
	})

	for name, cause := range map[string]error{
		"no rows":          pgx.ErrNoRows,
		"unique violation": &pgconn.PgError{Code: "23505"},
		"unknown code":     &pgconn.PgError{Code: "42P01"},
		"unknown error":    errors.New("driver exploded"),
	} {
		t.Run(name, func(t *testing.T) {
			fault := domain.ErrInternal(wrapError(cause))

			require.NotNil(t, fault.ReportLocation())
			assert.Contains(t, fault.ReportLocation().FunctionName, "TestWrapErrorOriginIsTheCaller")
			trace, ok := fault.StackTrace()
			require.True(t, ok)
			assert.Contains(t, string(trace), "TestWrapErrorOriginIsTheCaller")
		})
	}
}

// Wrapping keeps the driver error reachable: transaction retries read its code.
func TestWrapErrorKeepsDriverError(t *testing.T) {
	cause := &pgconn.PgError{Code: "40001"}

	got, ok := errors.AsType[*pgconn.PgError](wrapError(fmt.Errorf("query: %w", cause)))

	require.True(t, ok)
	assert.Same(t, cause, got)
}

// The fixed texts of a lost connection or transaction say what went wrong.
func TestWrapErrorNamesConnectionFailures(t *testing.T) {
	for _, cause := range []error{pgx.ErrTxClosed, pgx.ErrTxCommitRollback, pgconn.ErrConnClosed, io.ErrUnexpectedEOF} {
		got := wrapError(fmt.Errorf("query for alice@example.com: %w", cause))
		assert.EqualError(t, got, "unknown database error: cause="+cause.Error())
		assert.ErrorIs(t, got, cause)
	}
}
