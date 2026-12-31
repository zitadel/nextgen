package database

import (
	"fmt"
	"log/slog"

	"github.com/zitadel/nextgen/internal/errreport"
)

// The errors in this file wrap driver errors, whose text and fields can quote
// stored values. Error and LogValue therefore render only what [logSafeCause]
// takes from the original; Unwrap still returns it whole (ADR 030).

// NoRowFoundError is returned when QueryRow does not find any row.
// It wraps the dialect specific original error to provide more context.
type NoRowFoundError struct {
	original error
	errreport.Origin
}

func NewNoRowFoundError(original error) error {
	return &NoRowFoundError{
		original: original,
		Origin:   errreport.Capture(original, 1),
	}
}

func (e *NoRowFoundError) Error() string {
	return messageWithCause("no row found", e.original)
}

// LogValue implements [slog.LogValuer].
func (e *NoRowFoundError) LogValue() slog.Value {
	return logSafeValue("no_row_found", e.original, e.Origin)
}

func (e *NoRowFoundError) Is(target error) bool {
	_, ok := target.(*NoRowFoundError)
	return ok
}

func (e *NoRowFoundError) Unwrap() error {
	return e.original
}

// MultipleRowsFoundError is returned when QueryRow finds multiple rows.
// It wraps the dialect specific original error to provide more context.
type MultipleRowsFoundError struct {
	original error
	errreport.Origin
}

func NewMultipleRowsFoundError(original error) error {
	return &MultipleRowsFoundError{
		original: original,
		Origin:   errreport.Capture(original, 1),
	}
}

func (e *MultipleRowsFoundError) Error() string {
	return messageWithCause("multiple rows found", e.original)
}

// LogValue implements [slog.LogValuer].
func (e *MultipleRowsFoundError) LogValue() slog.Value {
	return logSafeValue("multiple_rows_found", e.original, e.Origin)
}

func (e *MultipleRowsFoundError) Is(target error) bool {
	_, ok := target.(*MultipleRowsFoundError)
	return ok
}

func (e *MultipleRowsFoundError) Unwrap() error {
	return e.original
}

type IntegrityType string

const (
	IntegrityTypeCheck   IntegrityType = "check"
	IntegrityTypeUnique  IntegrityType = "unique"
	IntegrityTypeForeign IntegrityType = "foreign"
	IntegrityTypeNotNull IntegrityType = "not null"
)

// IntegrityViolationError represents a generic integrity violation error.
// It wraps the dialect specific original error to provide more context.
type IntegrityViolationError struct {
	integrityType IntegrityType
	table         string
	constraint    string
	original      error
	errreport.Origin
}

func newIntegrityViolationError(typ IntegrityType, table, constraint string, original error) IntegrityViolationError {
	return IntegrityViolationError{
		integrityType: typ,
		table:         table,
		constraint:    constraint,
		original:      original,
		// Skips the exported constructor as well.
		Origin: errreport.Capture(original, 2),
	}
}

func (e *IntegrityViolationError) Error() string {
	return messageWithCause(
		fmt.Sprintf("integrity violation of type %q on %q (constraint: %q)", e.integrityType, e.table, e.constraint),
		e.original,
	)
}

// LogValue implements [slog.LogValuer].
func (e *IntegrityViolationError) LogValue() slog.Value {
	return logSafeValue("integrity_violation", e.original, e.Origin,
		slog.String("integrity_type", string(e.integrityType)),
		slog.String("table", e.table),
		slog.String("constraint", e.constraint),
	)
}

func (e *IntegrityViolationError) Constraint() string {
	return e.constraint
}

func (e *IntegrityViolationError) Is(target error) bool {
	_, ok := target.(*IntegrityViolationError)
	return ok
}

func (e *IntegrityViolationError) Unwrap() error {
	return e.original
}

// CheckError is returned when a check constraint fails.
type CheckError struct {
	IntegrityViolationError
}

func NewCheckError(table, constraint string, original error) error {
	return &CheckError{
		IntegrityViolationError: newIntegrityViolationError(IntegrityTypeCheck, table, constraint, original),
	}
}

func (e *CheckError) Is(target error) bool {
	_, ok := target.(*CheckError)
	return ok
}

func (e *CheckError) Unwrap() error {
	return &e.IntegrityViolationError
}

// UniqueError is returned when a unique constraint fails.
type UniqueError struct {
	IntegrityViolationError
}

func NewUniqueError(table, constraint string, original error) error {
	return &UniqueError{
		IntegrityViolationError: newIntegrityViolationError(IntegrityTypeUnique, table, constraint, original),
	}
}

func (e *UniqueError) Is(target error) bool {
	_, ok := target.(*UniqueError)
	return ok
}

func (e *UniqueError) Unwrap() error {
	return &e.IntegrityViolationError
}

// ForeignKeyError is returned when a foreign key constraint fails.
type ForeignKeyError struct {
	IntegrityViolationError
}

func NewForeignKeyError(table, constraint string, original error) error {
	return &ForeignKeyError{
		IntegrityViolationError: newIntegrityViolationError(IntegrityTypeForeign, table, constraint, original),
	}
}

func (e *ForeignKeyError) Is(target error) bool {
	_, ok := target.(*ForeignKeyError)
	return ok
}

func (e *ForeignKeyError) Unwrap() error {
	return &e.IntegrityViolationError
}

// NotNullError is returned when a not null constraint fails.
type NotNullError struct {
	IntegrityViolationError
}

func NewNotNullError(table, constraint string, original error) error {
	return &NotNullError{
		IntegrityViolationError: newIntegrityViolationError(IntegrityTypeNotNull, table, constraint, original),
	}
}

func (e *NotNullError) Is(target error) bool {
	_, ok := target.(*NotNullError)
	return ok
}

func (e *NotNullError) Unwrap() error {
	return &e.IntegrityViolationError
}

// ScanError is returned when scanning rows into objects failed.
type ScanError struct {
	original error
	errreport.Origin
}

func NewScanError(original error) error {
	return &ScanError{
		original: original,
		Origin:   errreport.Capture(original, 1),
	}
}

func (e *ScanError) Error() string {
	return messageWithCause("scan error", e.original)
}

// LogValue implements [slog.LogValuer].
func (e *ScanError) LogValue() slog.Value {
	return logSafeValue("scan", e.original, e.Origin)
}

func (e *ScanError) Is(target error) bool {
	_, ok := target.(*ScanError)
	return ok
}

func (e *ScanError) Unwrap() error {
	return e.original
}

// UnavailableError is returned when the database could not complete an
// operation for a transient reason and the caller may retry: a transaction that
// exhausted its abort retries under contention, a deadline reached while
// retrying, a backend that went away. Distinct from [UnknownError], which the
// caller has no reason to retry.
//
// Unwrap must keep returning the original: on Spanner the dialect wraps errors
// that are still inside a retrying transaction, and ReadWriteTransaction only
// retries while it can still find the gRPC status on the error (#788).
type UnavailableError struct {
	original error
	errreport.Origin
}

func NewUnavailableError(original error) error {
	return &UnavailableError{
		original: original,
		Origin:   errreport.Capture(original, 1),
	}
}

func (e *UnavailableError) Error() string {
	return messageWithCause("database unavailable", e.original)
}

// LogValue implements [slog.LogValuer].
func (e *UnavailableError) LogValue() slog.Value {
	return logSafeValue("unavailable", e.original, e.Origin)
}

func (e *UnavailableError) Is(target error) bool {
	_, ok := target.(*UnavailableError)
	return ok
}

func (e *UnavailableError) Unwrap() error {
	return e.original
}

// UnknownError is returned when an unknown error occurs.
type UnknownError struct {
	original error
	errreport.Origin
}

func NewUnknownError(original error) error {
	return &UnknownError{
		original: original,
		Origin:   errreport.Capture(original, 1),
	}
}

func (e *UnknownError) Error() string {
	return messageWithCause("unknown database error", e.original)
}

// LogValue implements [slog.LogValuer].
func (e *UnknownError) LogValue() slog.Value {
	return logSafeValue("unknown", e.original, e.Origin)
}

func (e *UnknownError) Is(target error) bool {
	_, ok := target.(*UnknownError)
	return ok
}

func (e *UnknownError) Unwrap() error {
	return e.original
}

// UnimplementedError is returned when a storage operation is not implemented
// for the active dialect.
type UnimplementedError struct {
	original error
	errreport.Origin
}

func NewUnimplementedError(original error) error {
	return &UnimplementedError{
		original: original,
		Origin:   errreport.Capture(original, 1),
	}
}

func (e *UnimplementedError) Error() string {
	return messageWithCause("unimplemented", e.original)
}

// LogValue implements [slog.LogValuer].
func (e *UnimplementedError) LogValue() slog.Value {
	return logSafeValue("unimplemented", e.original, e.Origin)
}

func (e *UnimplementedError) Is(target error) bool {
	_, ok := target.(*UnimplementedError)
	return ok
}

func (e *UnimplementedError) Unwrap() error {
	return e.original
}

type PermissionError struct {
	original error
	errreport.Origin
}

func NewPermissionError(original error) error {
	return &PermissionError{
		original: original,
		Origin:   errreport.Capture(original, 1),
	}
}

func (e *PermissionError) Error() string {
	return messageWithCause("permission error", e.original)
}

// LogValue implements [slog.LogValuer].
func (e *PermissionError) LogValue() slog.Value {
	return logSafeValue("permission", e.original, e.Origin)
}

func (e *PermissionError) Is(target error) bool {
	_, ok := target.(*PermissionError)
	return ok
}

func (e *PermissionError) Unwrap() error {
	return e.original
}

// GuardError is returned when a write was refused by a condition the
// statement checked atomically with it: the stored state no longer allows a
// change the caller decided on from an earlier read. Guard names the rule.
type GuardError struct {
	Guard string
}

// GuardAuthAttemptUser is the rule that an auth attempt's user cannot change
// once a factor other than the user's identifier is verified on it, and that
// such a factor binds only to the attempt's verified user.
const GuardAuthAttemptUser = "auth_attempt_user"

func NewGuardError(guard string) error {
	return &GuardError{Guard: guard}
}

func (e *GuardError) Error() string {
	return fmt.Sprintf("write refused by guard %q", e.Guard)
}

func (e *GuardError) Is(target error) bool {
	t, ok := target.(*GuardError)
	return ok && (t.Guard == "" || t.Guard == e.Guard)
}
