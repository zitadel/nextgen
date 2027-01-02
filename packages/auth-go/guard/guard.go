// Package guard decides whether a request can pass, and writes the answer when
// it cannot.
package guard

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/binding"
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/session"
)

// ZitadelGuard decides about one request.
type ZitadelGuard interface {
	Decide(request *http.Request) ZitadelGuardResult
}

// ZitadelBodyLimiter is a guard that limits the size of the body.
type ZitadelBodyLimiter interface {
	BodyLimit() int64
}

type outcome int

const (
	none outcome = iota
	proceed
	redirect
	refuse
)

// ZitadelGuardResult is what a guard decided. The zero value writes 500.
type ZitadelGuardResult struct {
	owner     any
	outcome   outcome
	principal dialect.ZitadelPrincipal
	session   *session.ZitadelUserSession
	redirect  login.ZitadelRedirect
	cookies   []*http.Cookie
	status    int
	code      failure.ZitadelErrorCode
	errorName string
	header    http.Header
	problem   *failure.ZitadelProblem
	cause     error
}

// Proceed lets the request pass. A nil session means a request with a token.
func Proceed(p dialect.ZitadelPrincipal, s *session.ZitadelUserSession) ZitadelGuardResult {
	return ZitadelGuardResult{outcome: proceed, principal: p, session: s}
}

// Redirect sends the user to another page.
func Redirect(r login.ZitadelRedirect) ZitadelGuardResult {
	return ZitadelGuardResult{outcome: redirect, redirect: r}
}

// Refusal is the answer that a guard gave to a request it refused. The error
// handlers of the framework adapters receive it.
type Refusal struct {
	// Status is the HTTP status code of the refusal.
	Status int
	// Header holds the headers of the refusal, such as WWW-Authenticate and
	// Set-Cookie. Content-Type is the type of Body.
	Header http.Header
	// Body is the body of a problem response. It is empty otherwise.
	Body []byte
	// Code is the error code of the refusal, which a problem response also carries.
	Code failure.ZitadelErrorCode
	// ErrorName is the error of the challenge, such as insufficient_scope or
	// invalid_token (RFC 6750). It is empty when the challenge names none.
	ErrorName string
}

// Error returns the status text of the refusal.
func (r *Refusal) Error() string { return http.StatusText(r.Status) }

// ZitadelRefuseOption adds to a refusal.
type ZitadelRefuseOption func(*ZitadelGuardResult)

// WithChallenge adds a WWW-Authenticate header.
func WithChallenge(c failure.ZitadelChallenge) ZitadelRefuseOption {
	return func(r *ZitadelGuardResult) { r.header.Add("WWW-Authenticate", c.String()) }
}

// WithErrorName names the error of the challenge, which Refusal.ErrorName carries.
func WithErrorName(name string) ZitadelRefuseOption {
	return func(r *ZitadelGuardResult) { r.errorName = name }
}

// WithHeader adds a header.
func WithHeader(name, value string) ZitadelRefuseOption {
	return func(r *ZitadelGuardResult) { r.header.Add(name, value) }
}

// WithProblem sends the body as application/problem+json.
func WithProblem(p failure.ZitadelProblem) ZitadelRefuseOption {
	return func(r *ZitadelGuardResult) { r.problem = &p }
}

// WithCause keeps the error behind the refusal.
func WithCause(err error) ZitadelRefuseOption {
	return func(r *ZitadelGuardResult) { r.cause = err }
}

// retryAfter is the wait in seconds that a temporary refusal names.
const retryAfter = "5"

// Refuse ends the request with a status. A 429 or 503 for a temporary error
// also says when to try again.
func Refuse(status int, code failure.ZitadelErrorCode, opts ...ZitadelRefuseOption) ZitadelGuardResult {
	r := ZitadelGuardResult{outcome: refuse, status: status, code: code, header: http.Header{}}
	for _, o := range opts {
		o(&r)
	}
	if (status == http.StatusServiceUnavailable || status == http.StatusTooManyRequests) && code.Temporary() && r.header.Get("Retry-After") == "" {
		r.header.Set("Retry-After", retryAfter)
	}
	return r
}

// WithCookies returns a copy that also sets the cookies.
func (r ZitadelGuardResult) WithCookies(cookies ...*http.Cookie) ZitadelGuardResult {
	r.cookies = append(slices.Clip(r.cookies), cookies...)
	return r
}

// WithHeaders returns a copy that also adds the headers to the answer, such as
// a new DPoP-Nonce for a request that can pass.
func (r ZitadelGuardResult) WithHeaders(header http.Header) ZitadelGuardResult {
	merged := r.header.Clone()
	if merged == nil {
		merged = http.Header{}
	}
	for name, values := range header {
		for _, v := range values {
			merged.Add(name, v)
		}
	}
	r.header = merged
	return r
}

// Allowed reports whether the request can pass.
func (r ZitadelGuardResult) Allowed() bool { return r.outcome == proceed }

// Code is the error code of a refusal.
func (r ZitadelGuardResult) Code() failure.ZitadelErrorCode { return r.code }

// Cause is the error behind a refusal.
func (r ZitadelGuardResult) Cause() error { return r.cause }

// Principal returns the caller of a request that can pass.
func (r ZitadelGuardResult) Principal() (dialect.ZitadelPrincipal, bool) {
	return r.principal, r.outcome == proceed && !r.principal.IsZero()
}

// Session returns the session of a request that can pass.
func (r ZitadelGuardResult) Session() (*session.ZitadelUserSession, bool) {
	return r.session, r.outcome == proceed && r.session != nil
}

// Write sends the answer. For a request that can pass it only sets the cookies.
func (r ZitadelGuardResult) Write(w http.ResponseWriter, request *http.Request) {
	for _, c := range r.cookies {
		setCookie(w, request, c)
	}
	// The cookies of a guard are those of a session, which no cache may keep.
	// The middleware in front of the guard can have written them already.
	caching := "no-store"
	if len(w.Header().Values("Set-Cookie")) > 0 {
		caching = "private, no-store"
		w.Header().Set("Cache-Control", caching)
	}
	switch r.outcome {
	case proceed:
		for name, values := range r.header {
			w.Header()[name] = append(w.Header()[name], values...)
		}
	case redirect:
		for _, c := range r.redirect.Cookies {
			setCookie(w, request, c)
		}
		if r.redirect.Location == nil {
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", caching)
		http.Redirect(w, request, r.redirect.Location.String(), http.StatusFound)
	case refuse:
		for name, values := range r.header {
			w.Header()[name] = append(w.Header()[name], values...)
		}
		if r.problem != nil {
			r.problem.Write(w)
			return
		}
		status := r.status
		if status < 400 {
			status = http.StatusInternalServerError
		}
		// A body comes only with the problem details option.
		w.WriteHeader(status)
	default:
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
	}
}

// setCookie writes a cookie that only travels over https, except to the own
// machine, where development runs on http.
func setCookie(w http.ResponseWriter, r *http.Request, c *http.Cookie) {
	http.SetCookie(w, cookieFor(r, c))
}

// cookieFor is the cookie as it is sent: Secure, unless the request is for the
// own machine.
func cookieFor(r *http.Request, c *http.Cookie) *http.Cookie {
	out := *c
	out.Secure = c.Secure || !wire.Loopback((&url.URL{Host: r.Host}).Hostname())
	return &out
}

// Context returns a context with the caller and the session of the result.
func (r ZitadelGuardResult) Context(ctx context.Context) context.Context {
	if p, ok := r.Principal(); ok {
		ctx = requestctx.WithApproved(requestctx.WithPrincipal(ctx, p), requestctx.Approval{Principal: p})
		if _, session := r.Session(); !session {
			ctx = requestctx.WithSession(ctx, nil)
		}
	}
	if s, ok := r.Session(); ok {
		ctx = requestctx.WithSession(ctx, *s)
	}
	return ctx
}

// sameCaller reports whether every check of one caller gives the same answer for
// the other.
func sameCaller(one, other dialect.ZitadelPrincipal) bool {
	return requestctx.SameCaller(one, other)
}

// chained refuses a guard that finds another caller than one before it on the
// same request. Guards that run after each other are one chain.
func chained(r *http.Request, result ZitadelGuardResult) ZitadelGuardResult {
	approval, _ := requestctx.Approved(r.Context(), r)
	earlier, approved := approval.Principal.(dialect.ZitadelPrincipal)
	p, ok := result.Principal()
	user := requestctx.SessionUser(r.Context(), r)
	if ok && ((approved && !sameCaller(earlier, p)) || (!approved && user != "" && user != string(p.ID()))) {
		return otherCaller(result)
	}
	return result
}

// approve gives the context of the handler behind the guard.
func approve(r *http.Request, g ZitadelGuard, result ZitadelGuardResult) context.Context {
	ctx := result.Context(r.Context())
	p, ok := result.Principal()
	if !ok {
		return ctx
	}
	approval, _ := requestctx.Approved(r.Context(), r)
	approval.Principal, approval.Request = p, requestctx.Credentials(r)
	approval.Owners = append(slices.Clip(approval.Owners), finderOf(g, result))
	return requestctx.WithApproved(ctx, approval)
}

// PrincipalFrom returns the caller that a guard put into the context.
func PrincipalFrom(ctx context.Context) (dialect.ZitadelPrincipal, bool) {
	p, ok := requestctx.Principal(ctx).(dialect.ZitadelPrincipal)
	return p, ok
}

// Middleware protects a handler with a guard. Stacked guards approve one caller.
// A guard with a body limit answers a larger body with 413 before the handler
// runs, and the handler reads the same bytes as before.
func Middleware(g ZitadelGuard, opts ...MiddlewareOption) func(http.Handler) http.Handler {
	var o middlewareOptions
	for _, f := range opts {
		f(&o)
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if g == nil {
				respond(w, r, ZitadelGuardResult{}, o.handle)
				return
			}
			limit := bodyLimit(g)
			if limit > 0 && r.Body != nil {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			result := chained(r, g.Decide(r))
			var body []byte
			if result.Allowed() && limit > 0 && r.Body != nil {
				b, err := io.ReadAll(r.Body)
				if err != nil {
					result = bodyError(result, err)
				}
				body = b
			}
			if !result.Allowed() {
				respond(w, r, result, o.handle)
				return
			}
			result.Write(w, r)
			passed := r.WithContext(approve(r, g, result))
			if body != nil {
				passed.Body = io.NopCloser(bytes.NewReader(body))
			}
			next.ServeHTTP(w, passed)
		})
	}
}

// bodyLimit is the largest body that the guard lets through, or zero.
func bodyLimit(g ZitadelGuard) int64 {
	if l, ok := g.(ZitadelBodyLimiter); ok {
		return max(l.BodyLimit(), 0)
	}
	return 0
}

// bodyError refuses a request whose body could not be read within the limit: 413
// for a body over the limit, and 500 for any other read error.
func bodyError(result ZitadelGuardResult, err error) ZitadelGuardResult {
	status := http.StatusInternalServerError
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		status = http.StatusRequestEntityTooLarge
	}
	return Refuse(status, "", WithCause(err)).WithCookies(result.cookies...).WithHeaders(result.header)
}

// MiddlewareOption changes how a Middleware answers.
type MiddlewareOption func(*middlewareOptions)

type middlewareOptions struct{ handle ErrorHandler }

// ErrorHandler answers a request that a guard refused. The status, the headers
// and the cookies of the refusal are already on w when it runs, except
// Content-Type, which the handler sets when it writes Body. The handler behind
// the guard never runs for a refused request. If the handler writes no response,
// the status of the refusal is sent with no body.
type ErrorHandler func(w http.ResponseWriter, r *http.Request, refusal *Refusal)

// WithErrorHandler lets the app answer a refused request with its own error
// handling. Without it, a refusal is written as it is.
func WithErrorHandler(handle ErrorHandler) MiddlewareOption {
	return func(o *middlewareOptions) { o.handle = handle }
}

// respond writes the answer of a guard that did not pass the request on. A
// redirect, and every refusal without an ErrorHandler, is written as it is.
func respond(w http.ResponseWriter, r *http.Request, result ZitadelGuardResult, handle ErrorHandler) {
	if result.outcome != refuse {
		result.Write(w, r)
		return
	}
	refusal := result.refusal(r)
	record(r, refusal)
	if handle == nil {
		result.Write(w, r)
		return
	}
	for name, values := range refusal.Header {
		if name == "Content-Type" {
			continue
		}
		for _, v := range values {
			w.Header().Add(name, v)
		}
	}
	answer := &answerWriter{ResponseWriter: w, status: refusal.Status}
	handle(answer, r, refusal)
	if !answer.wrote {
		w.WriteHeader(refusal.Status)
	}
}

// refusalKey is the context key of the slot that CaptureRefusal returns.
type refusalKey struct{}

// refusalSlot keeps the refusal of one request.
type refusalSlot struct{ refusal *Refusal }

// CaptureRefusal returns a context that keeps the refusal of a guard on a request
// that carries it, and a function that returns that refusal, or nil when the
// request was not refused. The adapters of the frameworks use it to pass the
// error code of a refusal on to their error handlers.
func CaptureRefusal(ctx context.Context) (context.Context, func() *Refusal) {
	slot := &refusalSlot{}
	return context.WithValue(ctx, refusalKey{}, slot), func() *Refusal { return slot.refusal }
}

// record keeps the refusal on the slot of the request, if the request has one.
func record(r *http.Request, refusal *Refusal) {
	if slot, ok := r.Context().Value(refusalKey{}).(*refusalSlot); ok {
		slot.refusal = refusal
	}
}

// refusal is the answer of a refused result as an ErrorHandler receives it.
func (r ZitadelGuardResult) refusal(request *http.Request) *Refusal {
	header := r.header.Clone()
	if header == nil {
		header = http.Header{}
	}
	for _, c := range r.cookies {
		header.Add("Set-Cookie", cookieFor(request, c).String())
	}
	status := r.status
	if status < http.StatusBadRequest {
		status = http.StatusInternalServerError
	}
	out := &Refusal{Status: status, Header: header, Code: r.code, ErrorName: r.errorName}
	if len(r.cookies) > 0 {
		header.Set("Cache-Control", "private, no-store")
	}
	if r.problem != nil {
		body, err := json.Marshal(r.problem)
		if err == nil {
			out.Body = body
		}
		header.Set("Content-Type", "application/problem+json")
		header.Set("Cache-Control", "no-store")
	}
	return out
}

// answerWriter records whether the error handler wrote a response. A body written
// before any status is sent with the status of the refusal.
type answerWriter struct {
	http.ResponseWriter
	status int
	wrote  bool
}

// WriteHeader sends the first status that the error handler writes.
func (w *answerWriter) WriteHeader(status int) {
	if w.wrote {
		return
	}
	w.wrote = true
	w.ResponseWriter.WriteHeader(status)
}

// Write sends the refusal's status with the first bytes, unless a status was set.
func (w *answerWriter) Write(p []byte) (int, error) {
	w.WriteHeader(w.status)
	return w.ResponseWriter.Write(p)
}

// Unwrap returns the writer behind it, for http.ResponseController.
func (w *answerWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// token68 are the characters of a Bearer token (RFC 9110).
const token68 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~+/="

// BearerToken reads the access token of a request. It gives present=false
// without one, also for a token of the DPoP scheme, and an error when the
// request is ambiguous: two headers, a token in the query, or a malformed value
// (RFC 6750).
func BearerToken(r *http.Request) (token string, present bool, err error) {
	token, scheme, err := binding.Token(r)
	if err != nil {
		return "", true, err
	}
	if scheme != binding.Bearer {
		return "", false, nil
	}
	if strings.Trim(token, token68) != "" {
		return "", true, failure.New(failure.CodeTokenInvalid, failure.Server("invalid_request", ""))
	}
	return token, true, nil
}
