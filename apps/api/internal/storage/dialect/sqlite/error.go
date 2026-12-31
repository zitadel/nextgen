package sqlite

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	libsqlite "modernc.org/sqlite"

	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// SQLite extended error codes for constraint violations.
// Reference: https://www.sqlite.org/rescode.html
const (
	sqliteConstraintCheck      = 275  // SQLITE_CONSTRAINT_CHECK       (19 | 1<<8)
	sqliteConstraintForeignKey = 787  // SQLITE_CONSTRAINT_FOREIGNKEY  (19 | 3<<8)
	sqliteConstraintUnique     = 2067 // SQLITE_CONSTRAINT_UNIQUE      (19 | 4<<8)
	sqliteConstraintNotNull    = 1299 // SQLITE_CONSTRAINT_NOTNULL     (19 | 5<<8)
	sqliteConstraintPrimaryKey = 1555 // SQLITE_CONSTRAINT_PRIMARYKEY  (19 | 6<<8)
)

var errTooManyRows = errors.New("sqlite: multiple rows in result set")

func wrapError(err error) error {
	if err == nil {
		return nil
	}
	// Every storage error is built below; its origin is the statement that failed.
	err = errreport.WithOrigin(err, 1)
	if errors.Is(err, sql.ErrNoRows) {
		return database.NewNoRowFoundError(err)
	}
	if errors.Is(err, errTooManyRows) {
		return database.NewMultipleRowsFoundError(err)
	}

	if sqliteErr, ok := errors.AsType[*libsqlite.Error](err); ok {
		table, constraint := violatedConstraint(sqliteErr)
		switch sqliteErr.Code() {
		case sqliteConstraintUnique, sqliteConstraintPrimaryKey:
			return database.NewUniqueError(table, constraint, err)
		case sqliteConstraintForeignKey:
			return database.NewForeignKeyError(table, constraint, err)
		case sqliteConstraintCheck:
			return database.NewCheckError(table, constraint, err)
		case sqliteConstraintNotNull:
			return database.NewNotNullError(table, constraint, err)
		}
		// Remaining SQLITE_CONSTRAINT_* extended codes (trigger, etc.).
		if sqliteErr.Code()&0xFF == 19 {
			return database.NewCheckError(table, constraint, err)
		}
		if text := schemaErrorPattern.FindString(sqliteErr.Error()); text != "" {
			return database.NewUnknownError(database.WithLogSafeText(err, text))
		}
		// The names of the primary code, the low byte of an extended one.
		if name, ok := libsqlite.ErrorCodeString[sqliteErr.Code()&0xFF]; ok {
			return database.NewUnknownError(database.WithLogSafeText(err, fmt.Sprintf("%s (%d)", name, sqliteErr.Code())))
		}
	}
	// database/sql does not export this error.
	if strings.HasSuffix(err.Error(), "sql: database is closed") {
		return database.NewUnknownError(database.WithLogSafeText(err, "sql: database is closed"))
	}

	return database.NewUnknownError(err)
}

var (
	// schemaErrorPattern matches the driver text of a statement that names
	// something the schema lacks, typically because migrations have not run.
	schemaErrorPattern = regexp.MustCompile(`no such (table|column): \S+`)
	// constraintPattern matches the driver text of a violated constraint. It
	// names columns ("users.project_id, users.id"), an index ("index 'uq'") or
	// a check constraint, never a value.
	constraintPattern = regexp.MustCompile(`(UNIQUE|NOT NULL|CHECK) constraint failed: (.+) \(\d+\)$`)
)

// violatedConstraint returns the names SQLite gives only in the error's text.
// Both are empty for a foreign key, which SQLite does not name, and table is
// empty where the text names an index or a check constraint.
func violatedConstraint(err *libsqlite.Error) (table, constraint string) {
	match := constraintPattern.FindStringSubmatch(err.Error())
	if match == nil {
		return "", ""
	}
	kind, name := match[1], match[2]
	if index, ok := strings.CutPrefix(name, "index "); ok {
		return "", strings.Trim(index, "'")
	}
	if kind != "CHECK" {
		table, _, _ = strings.Cut(name, ".")
	}
	return table, name
}
