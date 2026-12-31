package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"

	"github.com/zitadel/nextgen/internal/errreport"
)

// WithLogSafeText returns err with a text that may be logged in place of its
// own. A dialect uses it for the driver errors it knows; text must not quote a
// stored value.
func WithLogSafeText(err error, text string) error {
	return logSafeTextError{error: err, text: text}
}

type logSafeTextError struct {
	error
	text string
}

func (e logSafeTextError) Unwrap() error { return e.error }

// logSafeSentinels are the errors of the standard library a driver returns
// whose text is fixed.
var logSafeSentinels = []error{
	context.Canceled,
	context.DeadlineExceeded,
	io.ErrUnexpectedEOF,
	io.EOF,
	sql.ErrConnDone,
	sql.ErrTxDone,
}

// logSafeCause returns what may be logged of a driver error. Driver text can
// quote stored values (a duplicate key, a rejected enum value), so only text
// known not to is kept: our own errors, what the dialect vouched for with
// [WithLogSafeText], a network failure and the fixed [logSafeSentinels]. Any other error is named by its driver code, or else by the type of
// its root cause. The attribute is empty when none of these says anything.
func logSafeCause(original error) slog.Attr {
	if original == nil {
		return slog.Attr{}
	}
	if violation, ok := errors.AsType[*IntegrityViolationError](original); ok {
		return slog.String("cause", violation.Error())
	}
	if storageErr, ok := errors.AsType[Error](original); ok {
		return slog.String("cause", storageErr.Error())
	}
	if safe, ok := errors.AsType[logSafeTextError](original); ok {
		return slog.String("cause", safe.text)
	}
	// PostgreSQL's *pgconn.PgError.
	if coded, ok := errors.AsType[interface {
		error
		SQLState() string
	}](original); ok {
		return slog.String("sqlstate", coded.SQLState())
	}
	// SQLite's *sqlite.Error.
	if coded, ok := errors.AsType[interface {
		error
		Code() int
	}](original); ok {
		return slog.Int("sqlite_code", coded.Code())
	}
	if netErr, ok := errors.AsType[*net.OpError](original); ok {
		return slog.String("cause", netErr.Error())
	}
	for _, sentinel := range logSafeSentinels {
		if errors.Is(original, sentinel) {
			return slog.String("cause", sentinel.Error())
		}
	}
	root := original
	for next := errors.Unwrap(root); next != nil; next = errors.Unwrap(root) {
		root = next
	}
	causeType := fmt.Sprintf("%T", root)
	if causeType == "*errors.errorString" {
		// Every errors.New has this type, so it names nothing.
		return slog.Attr{}
	}
	return slog.String("cause_type", causeType)
}

func messageWithCause(message string, original error) string {
	cause := logSafeCause(original)
	if cause.Equal(slog.Attr{}) {
		return message
	}
	return message + ": " + cause.String()
}

// logSafeValue is the log value of a storage error: its kind as db_error, the
// typed fields, the log-safe cause, and the origin the way domain errors log
// it.
func logSafeValue(kind string, original error, origin errreport.Origin, fields ...slog.Attr) slog.Value {
	attrs := append([]slog.Attr{slog.String("db_error", kind)}, fields...)
	if cause := logSafeCause(original); !cause.Equal(slog.Attr{}) {
		attrs = append(attrs, cause)
	}
	if errreport.GCPReportingEnabled() {
		return slog.GroupValue(attrs...)
	}
	if loc := origin.ReportLocation(); loc != nil {
		attrs = append(attrs, slog.Any("reportLocation", loc))
	}
	if trace, ok := origin.StackTrace(); ok {
		attrs = append(attrs, slog.String("stackTrace", string(trace)))
	}
	return slog.GroupValue(attrs...)
}
