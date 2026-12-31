package domain

import (
	"errors"
	"log/slog"

	"github.com/zitadel/nextgen/internal/errreport"
)

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
	Parent  error  `json:"-"`
	errreport.Origin
}

func (e Error) Error() string {
	return e.Message
}

func (e Error) Unwrap() error {
	return e.Parent
}

func (e Error) Is(target error) bool {
	var t Error
	if !errors.As(target, &t) {
		return false
	}
	if e.Code != t.Code {
		return false
	}
	if t.Parent != nil {
		return errors.Is(e.Parent, t.Parent)
	}
	return true
}

func (e Error) As(target any) bool {
	t, ok := target.(*Error)
	if !ok {
		return false
	}
	*t = e
	return true
}

// LogValue implements [slog.LogValuer]. Details are client-facing and omitted
// from logs by default (ADR 030).
func (e Error) LogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("code", e.Code),
		slog.String("message", e.Message),
	}
	if e.Parent != nil {
		attrs = append(attrs, slog.Any("parent", e.Parent))
	}
	if errreport.GCPReportingEnabled() {
		return slog.GroupValue(attrs...)
	}
	if loc := e.ReportLocation(); loc != nil {
		attrs = append(attrs, slog.Any("reportLocation", loc))
	}
	if trace, ok := e.StackTrace(); ok {
		attrs = append(attrs, slog.String("stackTrace", string(trace)))
	}
	return slog.GroupValue(attrs...)
}

// BriefLogValue is the shape of an error logged below Error level: code,
// message, the cause chain and where the error was raised, in every log
// format. The stack stays on Error lines (ADR 030).
func (e Error) BriefLogValue() slog.Value {
	attrs := []slog.Attr{
		slog.String("code", e.Code),
		slog.String("message", e.Message),
	}
	if loc := e.ReportLocation(); loc != nil {
		attrs = append(attrs, slog.Any("reportLocation", loc))
	}
	var parent Error
	switch {
	case e.Parent == nil:
	case errors.As(e.Parent, &parent):
		// Its own brief value: Error() is only the message and would drop
		// the root cause, and LogValue would bring the stack back in.
		attrs = append(attrs, slog.Attr{Key: "parent", Value: parent.BriefLogValue()})
	default:
		attrs = append(attrs, slog.String("parent", e.Parent.Error()))
	}
	return slog.GroupValue(attrs...)
}

// Brief returns e as an error that logs through BriefLogValue and exposes
// no stack, for lines below Error level (ADR 030).
func (e Error) Brief() error { return briefError{e} }

type briefError struct{ e Error } // a field, not embedded: Origin's methods must not be promoted

func (b briefError) Error() string { return b.e.Message }

func (b briefError) LogValue() slog.Value { return b.e.BriefLogValue() }

// WithMessage returns a copy with the message overridden.
// Code is unchanged so errors.Is still matches the original sentinel.
func (e Error) WithMessage(msg string) Error {
	e.Message = msg
	return e
}

// WithDetails returns a copy with additional context attached.
// Code is unchanged so errors.Is still matches the original sentinel.
func (e Error) WithDetails(details any) Error {
	e.Details = details
	return e
}

// WithParent returns a copy wrapping a lower-level cause.
// Code is unchanged so errors.Is still matches the original sentinel.
func (e Error) WithParent(parent error) Error {
	e.Parent = parent
	e.Origin = errreport.Capture(parent, 1)
	return e
}

func newError(code string, message string, details any, parent error) Error {
	// Details is client-facing and only ever what a caller attaches explicitly;
	// Parent stays a log-only diagnostic and must not fall back into Details (ADR 030).
	if details == "" {
		details = nil
	}
	return Error{
		Code:    code,
		Message: message,
		Details: details,
		Parent:  parent,
		Origin:  errreport.Capture(parent, 2),
	}
}

func ErrNotImplemented() Error {
	return newError("not_implemented", "This feature is not implemented yet.", nil, nil)
}

// ErrInternal is the catch-all for unexpected errors that have no specific domain code.
func ErrInternal(err error) Error {
	return newError("internal", "An unexpected error occurred.", nil, err)
}

// ErrUnavailable is returned when a request failed for a transient reason and
// retrying it may succeed, typically a database transaction that exhausted its
// abort retries under contention. Separate from [ErrInternal] because the
// caller's correct response differs: retry, rather than report a bug.
func ErrUnavailable() Error {
	return newError("unavailable", "The service could not complete the request right now. Try again.", nil, nil)
}

// ErrRequestInvalid is returned when an incoming HTTP request fails structural
// validation (missing required fields, wrong types, failed regex, etc.)
// before it reaches domain logic.
func ErrRequestInvalid() Error {
	return newError("req.invalid", "The request is invalid and fails base validation (missing required fields, wrong types, failed regex, etc.). Check the details for more information.", nil, nil)
}

// ErrRequestNotFound is the answer to a path no API operation matches. It is
// raised by the router, before any operation runs, so no operation lists it
// (ADR 076).
func ErrRequestNotFound() Error {
	return newError("req.not_found", "No API operation matches this path.", nil, nil)
}

// RequestWrongHostDetails says where the API is, to a call that arrived on a
// project's domain.
type RequestWrongHostDetails struct {
	// ProjectID is the project whose login the hostname serves.
	ProjectID string `json:"project_id"`
	APIURL    string `json:"api_url"`
	// MCPURL is empty on a server without the MCP endpoint.
	MCPURL string `json:"mcp_url,omitempty"`
}

// ErrRequestWrongHost is the answer to a call of the API on a project's
// domain, which serves that project's login only (ADR 104 §5). As
// [ErrRequestNotFound] it is raised before any operation runs. details is a
// [RequestWrongHostDetails].
func ErrRequestWrongHost(details any) Error {
	return newError("req.wrong_host", "This hostname serves only a project's login and takes no API credential. Send the call to the API's own address.", details, nil)
}

// ErrRequestMethodNotAllowed is the answer to a path whose operations do not
// take the request's method; the response's Allow header lists the ones they
// take (ADR 076).
func ErrRequestMethodNotAllowed() Error {
	return newError("req.method_not_allowed", "The operations at this path do not accept this method.", nil, nil)
}

// ErrRequestTooLarge is the answer to a request whose body is longer than the
// server reads. Every operation that takes a body can answer it, so the API
// reference names it once and no operation lists it.
func ErrRequestTooLarge() Error {
	return newError("req.too_large", "The body of the request is too large.", nil, nil)
}

// serverFaultCodes are the codes that mean the server, or a system it depends
// on, failed to do its part, rather than the client asking for something it
// cannot have. A code that can also be caused by client input, such as an
// encryption key ID read from a presented token, is not listed.
var serverFaultCodes = map[string]bool{
	ErrInternal(nil).Code:                    true,
	ErrUnavailable().Code:                    true,
	ErrNotImplemented().Code:                 true,
	ErrEncryptionFailed(nil).Code:            true,
	ErrDecryptionFailed(nil).Code:            true,
	ErrSupportedEncryptionAlgorithm("").Code: true,
	ErrSigningKeyNotFound().Code:             true,
	ErrFailedToDecryptVariable(nil).Code:     true,
	ErrSessionTokenCreationFailed().Code:     true,
	ErrFlowIntegrity().Code:                  true,
	ErrFlowSSOUnavailable(nil).Code:          true,
	ErrSchemaFetchFailed(nil, nil).Code:      true,
	ErrIDPDiscoveryFailed(nil).Code:          true,
	ErrIDPExchangeFailed(nil).Code:           true,
	ErrIDPUserinfoFailed(nil).Code:           true,
	ErrIDPIDTokenInvalid(nil).Code:           true,
	ErrIDPSubjectInvalid(nil).Code:           true,
}

// IsServerFault reports whether err means the server failed rather than the
// client: an error that is not a domain [Error], or one whose code is a server
// fault. The HTTP layer answers a server fault with a 5xx, and a service span
// ends with status Error for one, so both read it from here.
func IsServerFault(err error) bool {
	e, ok := errors.AsType[Error](err)
	return !ok || serverFaultCodes[e.Code]
}

// RequestInvalidFieldDetails names a request field that failed validation.
// Producers must attach only the field path — never parser text or payload
// fragments (ADR 030 Decision 4 + 6).
type RequestInvalidFieldDetails struct {
	Field string `json:"field"`
}

type InvalidFieldPathsDetails struct {
	Fields []string `json:"fields"`
}
