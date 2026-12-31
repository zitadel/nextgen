package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-faster/errors"
	"github.com/go-faster/jx"
	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/ogen-go/ogen/validate"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/errorpage"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
)

// FullErrorInResponse attaches the unwrapped cause of an error to the response
// body under `details.parent`. It is a **test-only** aid: it turns an opaque
// "an unexpected error occurred" into the chain that produced it, which is what
// makes a red integration run diagnosable. Never enable it on a served
// instance — the chain carries internals (SQL, validation paths, wrapped
// library errors) that the client has no business seeing.
var FullErrorInResponse = atomic.Bool{}

// domainErrorDetails extracts a domain.Error from err and returns it as an
// api.ErrorDetails. If err is not a domain.Error, ErrInternal is used as
// the fallback so the response is always well-formed.
//
// Only Code, Message, and explicitly attached Details cross the wire.
// Parent and Origin metadata are diagnostics for logs and must never be serialized
// into API responses (ADR 030).
func domainErrorDetails(err error) api.ErrorDetails {
	var domErr domain.Error
	if !errors.As(err, &domErr) {
		domErr = domain.ErrInternal(err)
	}

	errDetails := api.ErrorDetails{
		Code:    api.ErrorCode(domErr.Code),
		Message: domErr.Message,
	}

	raw, hasProducer := marshalErrorDetails(domErr.Details)
	includeParent := FullErrorInResponse.Load() && domErr.Parent != nil
	if !hasProducer && !includeParent {
		return errDetails
	}

	wire := api.ErrorDetailsDetails{}
	if hasProducer {
		wire["details"] = raw
	}
	if includeParent {
		if errmap := createFullErrDetailsDetailsMap(domErr.Parent); errmap != nil {
			if j, err := json.Marshal(errmap); err == nil {
				wire["parent"] = j
			}
		}
	}
	if len(wire) == 0 {
		return errDetails
	}

	errDetails.Details = api.NewOptErrorDetailsDetails(wire)
	return errDetails
}

// marshalErrorDetails encodes producer-attached Details for the wire envelope
// under the legacy details.details slot (ADR 030). Returns false when there is
// nothing to send or encoding fails.
func marshalErrorDetails(details any) (jx.Raw, bool) {
	if details == nil {
		return nil, false
	}
	b, err := json.Marshal(details)
	if err != nil {
		return nil, false
	}
	return b, true
}

func createFullErrDetailsDetailsMap(err error) any {
	if err == nil {
		return nil
	}

	errmap := make(map[string]any)
	errmap["message"] = err.Error()
	errmap["type"] = fmt.Sprintf("%T", err)

	var domerr domain.Error
	if errors.As(err, &domerr) && domerr.Parent != nil {
		errmap["parent"] = createFullErrDetailsDetailsMap(domerr.Parent)
	}

	return errmap
}

func errorResponse(err error) *api.ErrorDetailsStatusCode {
	if domain.IsServerFault(err) {
		return serverFaultResponse(err)
	}
	var e domain.Error
	errors.As(err, &e)
	switch {
	case e.Code == domain.ErrAuthUnauthorized(nil).Code:
		return errorResponseWithStatusCode(http.StatusUnauthorized, e)
	case e.Code == domain.ErrInvalidToken().Code,
		e.Code == domain.ErrTokenRevoked().Code,
		// A key id a presented token names. A missing key of the server's own
		// is an internal error.
		e.Code == domain.ErrEncryptionKeyNotFound().Code:
		return errorResponseWithStatusCode(http.StatusUnauthorized, e)
	case e.Code == csrfInvalidCode:
		return errorResponseWithStatusCode(http.StatusForbidden, e)
	case e.Code == scopeInsufficientCode:
		return errorResponseWithStatusCode(http.StatusForbidden, e)
	case e.Code == projectMismatchCode:
		return errorResponseWithStatusCode(http.StatusForbidden, e)
	case strings.HasPrefix(e.Code, domain.PrefixAuthAttempt.ErrorCodePrefix("")):
		return authAttemptErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixSignIn.ErrorCodePrefix("")),
		strings.HasPrefix(e.Code, domain.PrefixSignUp.ErrorCodePrefix("")):
		return signInErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixFlow.ErrorCodePrefix("")):
		return flowErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixFlowDefinition.ErrorCodePrefix("")):
		return flowDefinitionErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixSession.ErrorCodePrefix("")):
		return sessionErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixJSONSchema.ErrorCodePrefix("")):
		return schemaErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixBranding.ErrorCodePrefix("")):
		return brandingErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixOAuthSettings.ErrorCodePrefix("")):
		return oauthSettingsErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixPolicy.ErrorCodePrefix("")):
		return policyErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixEnvironment.ErrorCodePrefix("")):
		return environmentErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixRelease.ErrorCodePrefix("")):
		return releaseErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixIDPConnection.ErrorCodePrefix("")):
		return idpErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixApplication.ErrorCodePrefix("")):
		return applicationErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixDeployment.ErrorCodePrefix("")):
		return deploymentErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixOrigin.ErrorCodePrefix("")):
		return originErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixEvent.ErrorCodePrefix("")):
		return eventErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixVariable.ErrorCodePrefix("")):
		return variableErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixUser.ErrorCodePrefix("")):
		return userErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixTeam.ErrorCodePrefix("")):
		return teamErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixDelegation.ErrorCodePrefix("")):
		return delegationErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixRoleAssignment.ErrorCodePrefix("")):
		return roleAssignmentErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixInvitation.ErrorCodePrefix("")):
		return invitationErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixConsent.ErrorCodePrefix("")):
		return consentErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixProject.ErrorCodePrefix("")):
		return projectErrorResponse(e)
	case strings.HasPrefix(e.Code, domain.PrefixPlatform.ErrorCodePrefix("")):
		return platformErrorResponse(e)
	case e.Code == domain.ErrRecentSignInRequired().Code:
		// The session is still good, so no 401: an SDK clears its cookie on one.
		return errorResponseWithStatusCode(http.StatusForbidden, e)
	case e.Code == domain.ErrPersonalAccessTokenInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, e)
	case e.Code == domain.ErrPersonalAccessTokenOwnerNotPlatform().Code,
		// The session is still good, so no 401: an SDK clears its cookie on one.
		e.Code == domain.ErrPersonalAccessTokenSignInRequired().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, e)
	case e.Code == domain.ErrPersonalAccessTokenNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, e)
	case strings.HasPrefix(e.Code, domain.PrefixClaimChallenge.ErrorCodePrefix("")),
		strings.HasPrefix(e.Code, domain.PrefixClaim.ErrorCodePrefix("")):
		return claimErrorResponse(e)
	// The OAuth endpoints and the sign-in flow answer these with errors of
	// their own; the status here is for an operation that lets one through.
	case e.Code == domain.ErrAuthCodeInvalid().Code,
		e.Code == domain.ErrAuthCodeNotIssued().Code,
		e.Code == domain.ErrAuthCodeRedirectURIMismatch().Code,
		e.Code == domain.ErrAuthCodeResourceMismatch().Code,
		e.Code == domain.ErrAuthCodeVerifierInvalid().Code,
		e.Code == domain.ErrAuthCodeVerifierMissing().Code,
		e.Code == domain.ErrAuthCodeVerifierUnexpected().Code,
		e.Code == domain.ErrClientDocumentInvalid("").Code,
		e.Code == domain.ErrClientDocumentNotAdmitted().Code,
		e.Code == domain.ErrClientDocumentUnavailable("").Code,
		e.Code == domain.ErrRefreshScopeNotGranted().Code,
		e.Code == domain.ErrRefreshTokenInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, e)
	case e.Code == domain.ErrRequestInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, e)
	case e.Code == domain.ErrRequestNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, e)
	case e.Code == domain.ErrRequestMethodNotAllowed().Code:
		return errorResponseWithStatusCode(http.StatusMethodNotAllowed, e)
	case e.Code == domain.ErrRequestTooLarge().Code:
		return errorResponseWithStatusCode(http.StatusRequestEntityTooLarge, e)
	default:
		return internalErrorResponse(err)
	}
}

// serverFaultResponse answers a [domain.IsServerFault] error: 501 for a
// feature that is not implemented, 503 for a transient failure worth retrying,
// and 500 for everything else. Only the outermost domain error counts, the
// one whose code the body carries: an internal error that wraps an
// unavailable one is a 500.
func serverFaultResponse(err error) *api.ErrorDetailsStatusCode {
	var e domain.Error
	errors.As(err, &e)
	switch e.Code {
	case domain.ErrNotImplemented().Code:
		return errorResponseWithStatusCode(http.StatusNotImplemented, err)
	case domain.ErrUnavailable().Code:
		return errorResponseWithStatusCode(http.StatusServiceUnavailable, err)
	default:
		return internalErrorResponse(err)
	}
}

// genericServerFault is the bare sentinel for the status serverFaultResponse
// gives fault, so the client learns that status without the message or parent
// the fault was raised with.
func genericServerFault(fault domain.Error) domain.Error {
	switch fault.Code {
	case domain.ErrNotImplemented().Code:
		return domain.ErrNotImplemented()
	case domain.ErrUnavailable().Code:
		return domain.ErrUnavailable()
	default:
		return domain.ErrInternal(nil)
	}
}

// errorResponse is a convenience helper for the common case where the caller
// knows exactly which HTTP status to use for this operation.
func errorResponseWithStatusCode(status int, err error) *api.ErrorDetailsStatusCode {
	return &api.ErrorDetailsStatusCode{
		StatusCode: status,
		Response:   domainErrorDetails(err),
	}
}

// internalErrorResponse returns a 500 for unexpected errors.
func internalErrorResponse(err error) *api.ErrorDetailsStatusCode {
	return errorResponseWithStatusCode(http.StatusInternalServerError, err)
}

// minRetryAfter is the least a 429 tells the client to wait: Retry-After
// counts whole seconds, and a wait of nothing would invite the retry that
// was just refused.
const minRetryAfter = time.Second

// OgenErrorHandler returns the ogen ErrorHandler that maps ogen's structural
// errors (decode, validate, security) and the handlers' domain errors into
// the ErrorDetails wire format, so all error responses are consistent
// regardless of where the error originates.
//
// retryAfter is what a user.password_hashing_busy 429 tells the client in
// Retry-After: what the handler waited before refusing, since the hashing
// limiter's queue drains within it and the next request stands a fair chance
// after as long again. It is rounded to whole seconds and floored at
// [minRetryAfter]. A 503 gets unavailableRetryAfter; no other response gets
// the header.
func OgenErrorHandler(retryAfter time.Duration) ogenerrors.ErrorHandler {
	seconds := strconv.Itoa(int(max(retryAfter.Round(time.Second), minRetryAfter) / time.Second))
	return func(ctx context.Context, w http.ResponseWriter, _ *http.Request, err error) {
		status, logged, details := apiError(err)

		// Decode and security fail before ogen's middleware names the operation.
		// Their errors carry it, and filling the holder lets the access line and
		// the audit middleware see it too.
		if operationID, _ := middleware.GetOperationIDContext(ctx); operationID == "" {
			var oc interface{ OperationID() string }
			if errors.As(err, &oc) {
				ctx = middleware.WithOperationIDContext(ctx, oc.OperationID())
			}
		}
		switch {
		case status >= http.StatusInternalServerError:
			errlog.LogFault(ctx, logged)
		case ssoMisconfigured(logged):
			errlog.LogLevel(ctx, slog.LevelWarn, logged)
		default:
			errlog.Log(ctx, logged)
		}
		if logged.Code == passwordHashingBusyCode {
			w.Header().Set("Retry-After", seconds)
		}
		// A 503 is a transient failure (the database's writer moving in a
		// failover, say): Retry-After tells a client it may try again soon.
		if status == http.StatusServiceUnavailable {
			w.Header().Set("Retry-After", unavailableRetryAfter)
		}
		// RFC 6750 §3.1: a token refused for a scope it lacks is answered
		// with the challenge that says so, which is where an OAuth client
		// looks before it reads a body: in the scheme the token came in (RFC
		// 9449 §7.1).
		if status == http.StatusForbidden && logged.Code == scopeInsufficientCode {
			challenge := `Bearer error="insufficient_scope"`
			if dpop.Sent(ctx) {
				challenge = dpop.Challenge(&dpop.Error{Code: "insufficient_scope", Description: "the token lacks a scope the operation needs"})
			}
			w.Header().Set("WWW-Authenticate", challenge)
		}
		// RFC 9449 §7.1: a refused proof, or a token refused for the key it
		// is bound to, is answered with the challenge that says why, beside
		// the bearer one for a token bound to no key.
		if refusal, ok := errors.Into[*dpop.Error](err); ok && status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", "Bearer")
			w.Header().Add("WWW-Authenticate", dpop.Challenge(refusal))
		}
		writeErrorResponse(ctx, w, &api.ErrorDetailsStatusCode{StatusCode: status, Response: details})
	}
}

// apiError maps an error to the status it answers, the error the log line carries
// and the response envelope.
func apiError(err error) (status int, logged domain.Error, details api.ErrorDetails) {
	hasDomain := errors.As(err, &logged)
	isSecurity := isSecurityError(err)

	// The security handler failed before it could say yes or no: the CSRF
	// request state was missing, or the token store or key store failed while
	// checking the credential. That is our fault, not a bad credential, so the
	// client gets a 500, 501 or 503 with the generic body for that status. The
	// cause goes to the log only, so a wiring mistake that breaks every cookie
	// request can be found there. An error without a domain code, such as
	// ogenerrors.ErrSecurityRequirementIsNotSatisfied, is a plain refusal and
	// falls through to the 401 below.
	if isSecurity && hasDomain && domain.IsServerFault(logged) {
		resp := serverFaultResponse(genericServerFault(logged))
		return resp.StatusCode, logged, resp.Response
	}

	// A session cookie request that failed the CSRF check comes wrapped in
	// ogen's SecurityError, but the caller is signed in and was refused. That
	// is a 403, not a 401.
	if hasDomain && logged.Code == csrfInvalidCode {
		return http.StatusForbidden, logged, domainErrorDetails(logged)
	}

	// A token issued for a person that lacks a scope the operation names is
	// a good credential refused for what it may do: 403, as RFC 6750 §3.1
	// has it, so a client does not sign in again for a token that would lack
	// the same scope.
	if hasDomain && logged.Code == scopeInsufficientCode {
		return http.StatusForbidden, logged, domainErrorDetails(logged)
	}

	// A project secret on a path of another project is a good credential
	// refused for where it was sent: 403, so a client does not retry it.
	if hasDomain && logged.Code == projectMismatchCode {
		return http.StatusForbidden, logged, domainErrorDetails(logged)
	}

	// Every other security failure is a missing or bad credential: 401.
	if isSecurity {
		logged = securityError(err)
		return http.StatusUnauthorized, logged, domainErrorDetails(logged)
	}

	// The decoder was still reading a body that is longer than the server takes.
	if tooLarge, ok := errors.Into[*http.MaxBytesError](err); ok {
		logged = domain.ErrRequestTooLarge().
			WithMessage(fmt.Sprintf("The body of the request is too large. It can have at most %d bytes.", tooLarge.Limit))
		resp := errorResponse(logged)
		return resp.StatusCode, logged, resp.Response
	}

	if isDecodeError(err) {
		// The client gets the fixed domain message, never ogen's decode text
		// (ADR 030). The parameter name or the field paths ogen rejected go
		// into details, so the client still learns what to fix.
		invalid := domain.ErrRequestInvalid()
		fields := invalidRequestFields(err)
		if len(fields) > 0 {
			invalid = invalid.WithDetails(domain.InvalidFieldPathsDetails{Fields: fields})
		}
		// ogen's decode text can quote the rejected value, and a request body
		// can hold a secret. The log gets the kind of failure and the field
		// paths only, never the ogen error itself.
		reason := "decode body"
		if _, ok := errors.Into[*ogenerrors.DecodeParamsError](err); ok {
			reason = "decode params"
		}
		if len(fields) > 0 {
			reason += ": fields " + strings.Join(fields, ", ")
		}
		return http.StatusBadRequest, invalid.WithParent(errors.New(reason)), domainErrorDetails(invalid)
	}

	// Anything else is a domain error a handler returned, or an unknown error
	// we treat as an internal fault.
	if !hasDomain {
		logged = domain.ErrInternal(err)
	}
	resp := errorResponse(logged)
	return resp.StatusCode, logged, resp.Response
}

// OgenNotFound answers a path no API operation matches (ADR 076). A browser
// navigation gets the error page, with home as its way on; everything else
// gets the req.not_found envelope, so a client can tell a path this server
// lacks from one that is not a Zitadel API at all. The Accept header decides,
// and Vary says so to caches.
func OgenNotFound(home *errorpage.Link) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept")
		notFound := domain.ErrRequestNotFound()
		if errorpage.Wants(r) {
			page := errorpage.NotFound(home)
			errlog.Log(r.Context(), notFound)
			errorpage.Write(w, r, page)
			return
		}
		resp := errorResponse(notFound)
		errlog.Log(r.Context(), notFound)
		writeErrorResponse(r.Context(), w, resp)
	}
}

// OgenMethodNotAllowed answers a path whose operations do not take the
// request's method with the req.method_not_allowed envelope and the Allow
// header ogen would have set (ADR 076). A path the API defines answers the
// envelope even to a browser: it is an API URL. A CORS preflight keeps ogen's
// own answer, 204 with the Access-Control-Allow-* headers ogen has already
// set.
func OgenMethodNotAllowed(w http.ResponseWriter, r *http.Request, allowed string) {
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Allow", allowed)
	notAllowed := domain.ErrRequestMethodNotAllowed()
	resp := errorResponse(notAllowed)
	errlog.Log(r.Context(), notAllowed)
	writeErrorResponse(r.Context(), w, resp)
}

// writeErrorResponse writes resp. The body is generated from the spec, so a
// body that does not marshal is a bug: the status still goes out, and the
// line says why the body did not.
func writeErrorResponse(ctx context.Context, w http.ResponseWriter, resp *api.ErrorDetailsStatusCode) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	data, err := resp.Response.MarshalJSON()
	if err != nil {
		errlog.LogFault(ctx, domain.ErrInternal(err).WithMessage("failed to encode the error response"))
		return
	}
	_, _ = w.Write(data)
}

// csrfInvalidCode is compared on every error response, so it is read once:
// building a domain.Error captures its origin.
var csrfInvalidCode = domain.ErrAuthCSRFInvalid().Code

// scopeInsufficientCode is the other 403 the security handler answers.
var scopeInsufficientCode = domain.ErrAuthScopeInsufficient().Code

var projectMismatchCode = domain.ErrAuthProjectMismatch().Code

// unavailableRetryAfter is what a 503 tells the client to wait, in seconds:
// a writer change takes seconds, and a client retrying after one mostly
// lands once it is over.
const unavailableRetryAfter = "1"

// passwordHashingBusyCode is the one 429 that carries Retry-After.
var passwordHashingBusyCode = domain.ErrUserPasswordHashingBusy().Code

func isSecurityError(err error) bool {
	var target *ogenerrors.SecurityError
	return errors.As(err, &target)
}

// securityError maps an ogen security failure to the auth.unauthorized
// wire contract. Session-only ops use sessionUnauthorizedMessage; dual-scheme
// ops stay on the default unauthorized message (ADR 030, Decision 4). A token
// refused for the key it is bound to says why on either: a client that signs
// proofs cannot fix one without it. So does a refusal the security handler
// gave its own message.
func securityError(err error) domain.Error {
	unauthorized := domain.ErrAuthUnauthorized(err)
	if refusal, ok := errors.Into[*dpop.Error](err); ok {
		return unauthorized.WithMessage("The access token was refused: " + refusal.Description)
	}
	if refusal, ok := errors.Into[domain.Error](err); ok && refusal.Code == unauthorized.Code {
		return unauthorized.WithMessage(refusal.Message)
	}
	if secErr := new(ogenerrors.SecurityError); errors.As(err, &secErr) && sessionCookieOperations[secErr.OperationContext.Name] {
		unauthorized = unauthorized.WithMessage(sessionUnauthorizedMessage)
	}
	return unauthorized
}

// invalidRequestFields names what a request that would not decode got wrong:
// the parameter (path, query, header or cookie) by its name in the spec, or
// the body's fields by bodyFieldPaths. Without it the req.invalid message
// would point at details that are not there.
func invalidRequestFields(err error) []string {
	var param *ogenerrors.DecodeParamError
	if errors.As(err, &param) && param.Name != "" {
		return []string{param.Name}
	}
	var operation interface{ OperationID() string }
	operationID := ""
	if errors.As(err, &operation) {
		operationID = operation.OperationID()
	}
	return bodyFieldPaths(operationID, err)
}

// bodyFieldPaths returns the dotted paths of the fields a body that would not
// decode got wrong, or nil when nothing names one, as for malformed JSON.
//
// ogen's decoder wraps a failure inside a field's value in a layer that names
// the field (`decode field "name"`), from the body's top down, so the names
// on the way to the failure are its path. A value of the wrong type ends the
// path there, an unexpected field is named by its key, and a validation
// failure under it (a field missing, a value outside its enum or pattern)
// names its own fields below the path; validation after decoding has no path
// above it. An object whose oneOf could not pick its variant names its
// discriminator below the path, the property the operation's document has it
// read (bodyDiscriminators): ogen's text names none. An agent that sent a body
// without reading its schema learns which field to fix whichever of these it
// got wrong.
//
// Only names are returned, never a layer's text past them: a leaf error can
// quote the rejected value.
func bodyFieldPaths(operationID string, err error) []string {
	var path []string
	variant := false
	layer := err
	for range maxDecodeLayers {
		if layer == nil {
			break
		}
		if verr, ok := layer.(*validate.Error); ok {
			return appendFieldPaths(nil, strings.Join(path, "."), verr)
		}
		own, next := layerMessage(layer)
		if name, ok := decodedFieldName(own); ok {
			path = append(path, name)
		} else if key, ok := unexpectedFieldName(own); ok && next == nil {
			path = append(path, key)
		} else if own == sumTypeUndetected && next == nil {
			// The object has no discriminator.
			variant = true
			break
		} else if own == sumTypeCapture {
			// The capture that reads the discriminator also reads the rest
			// of the object, so a body that is no JSON fails in it too. Only
			// a body that is JSON failed on the discriminator's value.
			variant = wellFormedBody(err)
			break
		}
		layer = next
	}
	if variant {
		if property, ok := bodyDiscriminators()[operationID][strings.Join(path, ".")]; ok {
			path = append(path, property)
		}
	}
	if len(path) == 0 {
		return nil
	}
	return []string{strings.Join(path, ".")}
}

// wellFormedBody reports whether the body a decode error carries is JSON.
// Only that is read of it, never its text.
func wellFormedBody(err error) bool {
	var body *ogenerrors.DecodeBodyError
	return errors.As(err, &body) && json.Valid(body.Body)
}

// What ogen's generated decoder says of a oneOf that could not pick its
// variant: the discriminator's value was no string or named no variant
// (inside the capture that reads it), or the object had no discriminator.
const (
	sumTypeCapture    = "capture"
	sumTypeUndetected = "unable to detect sum type variant"
)

// maxDecodeLayers bounds the error chain bodyFieldPaths reads: deeper than
// any body the spec declares nests, and short of a chain that never ends.
const maxDecodeLayers = 256

// maxFieldName is the longest name bodyFieldPaths repeats. An unexpected
// field's key is the client's own, and a longer one names nothing a client
// needs to be told.
const maxFieldName = 128

// layerMessage is what one layer of an error chain says itself, without the
// layers below it, and the layer below.
func layerMessage(layer error) (string, error) {
	// ogen joins a request's decode error with its closers' errors, which
	// are nil unless closing failed: the decode error comes first.
	if joined, ok := layer.(interface{ Unwrap() []error }); ok {
		for _, next := range joined.Unwrap() {
			if next != nil {
				return "", next
			}
		}
		return "", nil
	}
	if formatter, ok := layer.(errors.Formatter); ok {
		var own layerPrinter
		next := formatter.FormatError(&own)
		return own.text.String(), next
	}
	next := errors.Unwrap(layer)
	if next == nil {
		return layer.Error(), nil
	}
	return strings.TrimSuffix(layer.Error(), ": "+next.Error()), next
}

// layerPrinter takes what one layer of an error chain prints of itself, and
// asks for no detail, so a layer that holds the body does not print it.
type layerPrinter struct{ text strings.Builder }

func (p *layerPrinter) Print(args ...any)                 { fmt.Fprint(&p.text, args...) }
func (p *layerPrinter) Printf(format string, args ...any) { fmt.Fprintf(&p.text, format, args...) }
func (p *layerPrinter) Detail() bool                      { return false }

// decodedFieldName reads the field a decode layer names: ogen's generated
// decoder wraps a field's failure as `decode field "name"`.
func decodedFieldName(message string) (string, bool) {
	quoted, ok := strings.CutPrefix(message, "decode field ")
	if !ok {
		return "", false
	}
	return fieldName(quoted)
}

// unexpectedFieldName reads the key of a field a body declares no property
// for: ogen refuses one as `unexpected field "key"`.
func unexpectedFieldName(message string) (string, bool) {
	quoted, ok := strings.CutPrefix(message, "unexpected field ")
	if !ok {
		return "", false
	}
	return fieldName(quoted)
}

func fieldName(quoted string) (string, bool) {
	name, err := strconv.Unquote(quoted)
	if err != nil || name == "" || len(name) > maxFieldName {
		return "", false
	}
	return name, true
}

// appendFieldPaths appends the dotted paths of the fields ogen's validation
// rejected, under prefix. For map-typed fields (for example claim_mapping,
// verified_claims, static_authorize_parameters) the generated validator names
// an entry by the client's own key, so a path like connection.claim_mapping.<key>
// echoes client input as a name, never a value or decoder text, which ADR 030
// allows.
func appendFieldPaths(paths []string, prefix string, verr *validate.Error) []string {
	for _, field := range verr.Fields {
		path := field.Name
		if prefix != "" {
			path = prefix + "." + field.Name
		}
		var nested *validate.Error
		if errors.As(field.Error, &nested) {
			paths = appendFieldPaths(paths, path, nested)
			continue
		}
		paths = append(paths, path)
	}
	return paths
}

func isDecodeError(err error) bool {
	var decodeParams *ogenerrors.DecodeParamsError
	var decodeRequest *ogenerrors.DecodeRequestError
	return errors.As(err, &decodeParams) || errors.As(err, &decodeRequest)
}
