// Package failure holds the errors with stable codes, and the problem body and
// challenge that a refusal carries. It imports no other package of the library.
package failure

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// ZitadelErrorCode is one code from the closed list. It implements error, so
// errors.Is(err, CodeTokenExpired) matches any error with that code.
type ZitadelErrorCode string

// The closed list of error codes.
const (
	CodeAssuranceRequired ZitadelErrorCode = "assurance_required"
	CodeCallbackInvalid   ZitadelErrorCode = "callback_invalid"
	CodeConfigInvalid     ZitadelErrorCode = "config_invalid"
	CodeCredentialFailed  ZitadelErrorCode = "credential_failed"
	CodeIssuerMismatch    ZitadelErrorCode = "issuer_mismatch"
	CodeIssuerNotAllowed  ZitadelErrorCode = "issuer_not_allowed"
	CodeLoginRefused      ZitadelErrorCode = "login_refused"
	CodeLoginRequired     ZitadelErrorCode = "login_required"
	CodePermissionMissing ZitadelErrorCode = "permission_missing"
	CodeProofInvalid      ZitadelErrorCode = "proof_invalid"
	CodeProofRepeated     ZitadelErrorCode = "proof_repeated"
	CodeRenewalRefused    ZitadelErrorCode = "renewal_refused"
	CodeServerRefused     ZitadelErrorCode = "server_refused"
	CodeServerUnavailable ZitadelErrorCode = "server_unavailable"
	CodeSessionTooLarge   ZitadelErrorCode = "session_too_large"
	CodeStoreUnavailable  ZitadelErrorCode = "store_unavailable"
	CodeTokenExpired      ZitadelErrorCode = "token_expired"
	CodeTokenInvalid      ZitadelErrorCode = "token_invalid"
	CodeTryAgain          ZitadelErrorCode = "try_again"
	CodeWebhookInvalid    ZitadelErrorCode = "webhook_invalid"
)

// Error returns the code.
func (c ZitadelErrorCode) Error() string { return "zitadel: " + string(c) }

// Temporary reports whether the same call can work later.
func (c ZitadelErrorCode) Temporary() bool {
	switch c {
	case CodeCredentialFailed, CodeServerUnavailable, CodeStoreUnavailable, CodeTryAgain:
		return true
	}
	return false
}

// HTTPStatus is the status with which a guard answers an error of this code.
func (c ZitadelErrorCode) HTTPStatus() int {
	switch c {
	case CodeCallbackInvalid, CodeIssuerMismatch:
		return http.StatusBadRequest
	case CodeAssuranceRequired, CodeLoginRequired, CodeProofInvalid, CodeProofRepeated,
		CodeTokenExpired, CodeTokenInvalid, CodeWebhookInvalid:
		return http.StatusUnauthorized
	case CodeLoginRefused, CodePermissionMissing:
		return http.StatusForbidden
	case CodeServerRefused:
		return http.StatusBadGateway
	case CodeCredentialFailed, CodeServerUnavailable, CodeStoreUnavailable, CodeTryAgain:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// ZitadelAuthError is the error of every call of the library. Its message holds
// the code and never the error_description of the server.
type ZitadelAuthError struct {
	Code              ZitadelErrorCode
	Standard          string
	ServerError       string
	ServerDescription string
	Temporary         bool
	// Field names the wrong or missing value of a config_invalid error.
	Field string
	// LoginURL starts a new login, only for login_required.
	LoginURL *url.URL
	Cause    error
}

// ZitadelErrorOption sets one field of a new error.
type ZitadelErrorOption func(*ZitadelAuthError)

// Cause sets the error that led to this one.
func Cause(err error) ZitadelErrorOption { return func(e *ZitadelAuthError) { e.Cause = err } }

// Standard names the standard whose rule failed.
func Standard(name string) ZitadelErrorOption {
	return func(e *ZitadelAuthError) { e.Standard = name }
}

// Server keeps the error answer of the server in its own fields.
func Server(code, description string) ZitadelErrorOption {
	return func(e *ZitadelAuthError) { e.ServerError, e.ServerDescription = code, description }
}

// Field names the wrong or missing value.
func Field(name string) ZitadelErrorOption { return func(e *ZitadelAuthError) { e.Field = name } }

// LoginURL sets the address that starts a new login.
func LoginURL(u *url.URL) ZitadelErrorOption {
	return func(e *ZitadelAuthError) { e.LoginURL = u }
}

// New builds an error with a code.
func New(code ZitadelErrorCode, opts ...ZitadelErrorOption) *ZitadelAuthError {
	e := &ZitadelAuthError{Code: code, Temporary: code.Temporary()}
	for _, o := range opts {
		o(e)
	}
	return e
}

// ConfigInvalid says that the named setting or part is wrong or missing.
func ConfigInvalid(field string, opts ...ZitadelErrorOption) *ZitadelAuthError {
	return New(CodeConfigInvalid, append(opts, Field(field))...)
}

// StoreUnavailable is the error of an own store or cache that cannot answer.
func StoreUnavailable(cause error) *ZitadelAuthError {
	return New(CodeStoreUnavailable, Cause(cause))
}

// LoginRefused is the error of an own login hook that refuses a login.
func LoginRefused(reason string) *ZitadelAuthError {
	return New(CodeLoginRefused, Server(reason, ""))
}

// Error returns the code, the field and the cause.
func (e *ZitadelAuthError) Error() string {
	var b strings.Builder
	b.WriteString(e.Code.Error())
	if e.Field != "" {
		b.WriteString(": " + e.Field)
	}
	if e.ServerError != "" {
		b.WriteString(": " + strconv.Quote(e.ServerError))
	}
	if errors.Is(e.Cause, context.Canceled) || errors.Is(e.Cause, context.DeadlineExceeded) {
		b.WriteString(": " + e.Cause.Error())
	}
	return b.String()
}

// Is matches a ZitadelErrorCode with the same value.
func (e *ZitadelAuthError) Is(target error) bool {
	code, ok := target.(ZitadelErrorCode)
	return ok && code == e.Code
}

// Unwrap returns the cause.
func (e *ZitadelAuthError) Unwrap() error { return e.Cause }

// CodeOf returns the code of an error of the library, or an empty code.
func CodeOf(err error) ZitadelErrorCode {
	if e, ok := errors.AsType[*ZitadelAuthError](err); ok {
		return e.Code
	}
	if c, ok := errors.AsType[ZitadelErrorCode](err); ok {
		return c
	}
	return ""
}

// ZitadelProblem is an error body as RFC 9457 defines it.
type ZitadelProblem struct {
	Type       string
	Title      string
	Status     int
	Detail     string
	Instance   string
	Extensions map[string]any
}

// MarshalJSON writes the members, with the extensions at the top level. An
// extension never replaces a member of the standard.
func (p ZitadelProblem) MarshalJSON() ([]byte, error) {
	m := map[string]any{}
	maps.Copy(m, p.Extensions)
	for k, v := range map[string]string{"type": p.Type, "title": p.Title, "detail": p.Detail, "instance": p.Instance} {
		if v != "" {
			m[k] = v
		}
	}
	if p.Status != 0 {
		m["status"] = p.Status
	}
	return json.Marshal(m)
}

// Write sends the problem as application/problem+json.
func (p ZitadelProblem) Write(w http.ResponseWriter) {
	status := p.Status
	if status == 0 {
		status = http.StatusInternalServerError
	}
	body, err := json.Marshal(p)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// ZitadelChallenge is one WWW-Authenticate challenge (RFC 6750, RFC 9470,
// RFC 9728). Scope names and acr values are plain wire strings.
type ZitadelChallenge struct {
	// Scheme is Bearer when empty.
	Scheme           string
	Realm            string
	Error            string
	ErrorDescription string
	Scope            []string
	ACRValues        []string
	MaxAgeSeconds    *int
	ResourceMetadata string
	// Algs are the algorithms of DPoP proofs (RFC 9449).
	Algs []string
}

var quoter = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\r", "", "\n", "")

// String builds the header value.
func (c ZitadelChallenge) String() string {
	var params []string
	add := func(name, value string) {
		if value != "" {
			params = append(params, name+`="`+quoter.Replace(value)+`"`)
		}
	}
	add("realm", c.Realm)
	add("error", c.Error)
	add("error_description", c.ErrorDescription)
	add("scope", strings.Join(c.Scope, " "))
	add("acr_values", strings.Join(c.ACRValues, " "))
	if c.MaxAgeSeconds != nil {
		params = append(params, "max_age="+strconv.Itoa(*c.MaxAgeSeconds))
	}
	add("resource_metadata", c.ResourceMetadata)
	add("algs", strings.Join(c.Algs, " "))
	scheme := c.Scheme
	if scheme == "" {
		scheme = "Bearer"
	}
	if len(params) == 0 {
		return scheme
	}
	return scheme + " " + strings.Join(params, ", ")
}

// ParseChallenge reads the first Bearer or DPoP challenge of the header values.
func ParseChallenge(headers []string) (ZitadelChallenge, bool) {
	for _, header := range headers {
		scheme, rest, _ := strings.Cut(strings.TrimSpace(header), " ")
		if !strings.EqualFold(scheme, "Bearer") && !strings.EqualFold(scheme, "DPoP") {
			continue
		}
		c := ZitadelChallenge{Scheme: scheme}
		for name, value := range params(rest) {
			switch name {
			case "realm":
				c.Realm = value
			case "error":
				c.Error = value
			case "error_description":
				c.ErrorDescription = value
			case "scope":
				c.Scope = slices.Clip(strings.Fields(value))
			case "acr_values":
				c.ACRValues = strings.Fields(value)
			case "max_age":
				if n, err := strconv.Atoi(value); err == nil && n >= 0 {
					c.MaxAgeSeconds = &n
				}
			case "algs":
				c.Algs = strings.Fields(value)
			case "resource_metadata":
				c.ResourceMetadata = value
			}
		}
		return c, true
	}
	return ZitadelChallenge{}, false
}

func params(s string) map[string]string {
	out := map[string]string{}
	for {
		s = strings.TrimLeft(s, " \t,")
		name, rest, ok := strings.Cut(s, "=")
		if !ok {
			return out
		}
		name = strings.ToLower(strings.TrimSpace(name))
		rest = strings.TrimLeft(rest, " \t")
		var value strings.Builder
		if strings.HasPrefix(rest, `"`) {
			i := 1
			for ; i < len(rest) && rest[i] != '"'; i++ {
				if rest[i] == '\\' && i+1 < len(rest) {
					i++
				}
				value.WriteByte(rest[i])
			}
			s = rest[min(i+1, len(rest)):]
		} else {
			token, tail, _ := strings.Cut(rest, ",")
			value.WriteString(strings.TrimSpace(token))
			s = tail
		}
		if _, seen := out[name]; !seen {
			out[name] = value.String()
		}
	}
}
