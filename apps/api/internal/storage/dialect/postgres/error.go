package postgres

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const (
	ZIT01 = "ZIT01" // custom error code to express missing permissions by the end-user
)

func wrapError(err error) error {
	if err == nil {
		return nil
	}
	// Every storage error is built below; its origin is the statement that failed.
	err = errreport.WithOrigin(err, 1)
	if errors.Is(err, pgx.ErrNoRows) {
		return database.NewNoRowFoundError(err)
	}
	if errors.Is(err, pgx.ErrTooManyRows) {
		return database.NewMultipleRowsFoundError(err)
	}

	if pgxErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return wrapPgError(pgxErr, err)
	}

	// scany only exports its errors as strings
	if strings.HasPrefix(err.Error(), "scany: expected 1 row, got: ") {
		return database.NewMultipleRowsFoundError(err)
	}
	if strings.HasPrefix(err.Error(), "scany:") || strings.HasPrefix(err.Error(), "scanning:") {
		return database.NewScanError(err)
	}

	for _, sentinel := range []error{pgx.ErrTxClosed, pgx.ErrTxCommitRollback, pgconn.ErrConnClosed} {
		if errors.Is(err, sentinel) {
			return database.NewUnknownError(database.WithLogSafeText(err, sentinel.Error()))
		}
	}

	return database.NewUnknownError(err)
}

// wrapPgError picks the storage error for pgErr, which err carries.
func wrapPgError(pgErr *pgconn.PgError, err error) error {
	switch pgErr.Code {
	// 23514: check_violation - A value violates a CHECK constraint.
	case "23514":
		return database.NewCheckError(pgErr.TableName, pgErr.ConstraintName, err)
	// 23505: unique_violation - A value violates a UNIQUE constraint.
	case "23505":
		return database.NewUniqueError(pgErr.TableName, pgErr.ConstraintName, err)
	// 23503: foreign_key_violation - A value violates a foreign key constraint.
	case "23503":
		return database.NewForeignKeyError(pgErr.TableName, pgErr.ConstraintName, err)
	// 23502: not_null_violation - A value violates a NOT NULL constraint.
	case "23502":
		return database.NewNotNullError(pgErr.TableName, pgErr.ConstraintName, err)
	// 22P02: integrity violation - A value is being inserted into a enum that is not valid
	case "22P02":
		return database.NewCheckError(pgErr.TableName, pgErr.ConstraintName, err)
	// ZIT01: missing permissions by the end-user
	case ZIT01:
		return database.NewPermissionError(err)
	default:
		return database.NewUnknownError(err)
	}
}
