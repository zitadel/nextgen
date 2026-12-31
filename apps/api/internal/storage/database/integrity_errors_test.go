package database_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const storedValue = "9f86d081"

func logLine(t *testing.T, err error) (record map[string]any, line string) {
	t.Helper()
	var out bytes.Buffer
	slog.New(slog.NewJSONHandler(&out, nil)).Error("failed", slog.Any("err", err))
	require.NoError(t, json.Unmarshal(out.Bytes(), &record))
	return record["err"].(map[string]any), out.String()
}

func typedErrors(original error) map[string]error {
	return map[string]error{
		"no_row_found":        database.NewNoRowFoundError(original),
		"multiple_rows_found": database.NewMultipleRowsFoundError(original),
		"check":               database.NewCheckError("users", "users_check", original),
		"unique":              database.NewUniqueError("users", "users_check", original),
		"foreign":             database.NewForeignKeyError("users", "users_check", original),
		"not null":            database.NewNotNullError("users", "users_check", original),
		"scan":                database.NewScanError(original),
		"unavailable":         database.NewUnavailableError(original),
		"unknown":             database.NewUnknownError(original),
		"unimplemented":       database.NewUnimplementedError(original),
		"permission":          database.NewPermissionError(original),
	}
}

// Neither the driver's text nor its detail reaches a log line, whichever way
// the error is logged; the typed fields and the driver's code do.
func TestTypedErrorsAreLogSafe(t *testing.T) {
	original := &pgconn.PgError{
		Code:    "23505",
		Message: "rejected " + storedValue,
		Detail:  "Key (value_hash)=(" + storedValue + ") already exists.",
	}
	for kind, err := range typedErrors(original) {
		t.Run(kind, func(t *testing.T) {
			logged, line := logLine(t, err)
			assert.NotContains(t, line, storedValue)
			assert.Equal(t, "23505", logged["sqlstate"])
			switch kind {
			case "check", "unique", "foreign", "not null":
				assert.Equal(t, "integrity_violation", logged["db_error"])
				assert.Equal(t, kind, logged["integrity_type"])
				assert.Equal(t, "users", logged["table"])
				assert.Equal(t, "users_check", logged["constraint"])
			default:
				assert.Equal(t, kind, logged["db_error"])
			}

			for _, wrapper := range []error{
				fmt.Errorf("create user: %w", err),
				domain.ErrInternal(err),
				domain.ErrInternal(err).Brief(),
			} {
				var out bytes.Buffer
				slog.New(slog.NewJSONHandler(&out, nil)).Error("failed", slog.Any("err", wrapper))
				assert.NotContains(t, out.String(), storedValue)
				assert.Contains(t, out.String(), "23505")
			}
			assert.ErrorIs(t, err, original, "the driver error stays in the chain")
		})
	}
}

func TestTypedErrorsLogTheirCause(t *testing.T) {
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	for name, tc := range map[string]struct {
		original error
		want     string
	}{
		"none":              {nil, "unknown database error"},
		"unnamed":           {errors.New(storedValue), "unknown database error"},
		"by type":           {fmt.Errorf("%s: %w", storedValue, &json.SyntaxError{}), "unknown database error: cause_type=*json.SyntaxError"},
		"network":           {fmt.Errorf("%s: %w", storedValue, refused), "unknown database error: cause=dial tcp: connection refused"},
		"deadline":          {fmt.Errorf("%s: %w", storedValue, context.DeadlineExceeded), "unknown database error: cause=context deadline exceeded"},
		"our own":           {fmt.Errorf("%s: %w", storedValue, database.ErrInvalidCursor()), "unknown database error: cause=The provided cursor is invalid."},
		"storage violation": {database.NewForeignKeyError("a", "b", nil), `unknown database error: cause=integrity violation of type "foreign" on "a" (constraint: "b")`},
	} {
		t.Run(name, func(t *testing.T) {
			assert.EqualError(t, database.NewUnknownError(tc.original), tc.want)
		})
	}
}

// A typed error is located where it was constructed, and one wrapping another
// keeps the deepest location.
func TestTypedErrorsCaptureOrigin(t *testing.T) {
	errreport.EnableLocation(true)
	errreport.EnableStack(true)
	t.Cleanup(func() {
		errreport.EnableLocation(false)
		errreport.EnableStack(false)
	})
	for kind, err := range typedErrors(nil) {
		t.Run(kind, func(t *testing.T) {
			logged, _ := logLine(t, err)
			location, ok := logged["reportLocation"].(map[string]any)
			require.True(t, ok)
			assert.Contains(t, location["filePath"], "integrity_errors_test.go")
			assert.Contains(t, logged, "stackTrace")

			outer, _ := logLine(t, database.NewUnknownError(err))
			assert.Equal(t, location, outer["reportLocation"])
		})
	}

	errreport.GCPReporting(true)
	t.Cleanup(func() { errreport.GCPReporting(false) })
	logged, _ := logLine(t, database.NewUnknownError(nil))
	assert.NotContains(t, logged, "reportLocation", "the GCP handler adds it")
	assert.NotContains(t, logged, "stackTrace", "the GCP handler adds it")
}
