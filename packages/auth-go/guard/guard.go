// Package guard decides whether a request can pass, and writes the answer when
// it cannot.
package guard

import (
	"context"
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
}

// Error returns the status text of the refusal.
func (r *Refusal) Error() string { return http.StatusText(r.Status) }

// ZitadelRefuseOption adds to a refusal.
type ZitadelRefuseOption func(*ZitadelGuardResult)

// WithChallenge adds a WWW-Authenticate header.
func WithChallenge(c failure.ZitadelChallenge) ZitadelRefuseOption {
	return func(r *ZitadelGuardResult) { r.header.Add("WWW-Authenticate", c.String()) }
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
	out := *c
	out.Secure = c.Secure || !wire.Loopback((&url.URL{Host: r.Host}).Hostname())
	http.SetCookie(w, &out)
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
func Middleware(g ZitadelGuard) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if g == nil {
				ZitadelGuardResult{}.Write(w, r)
				return
			}
			if l, ok := g.(ZitadelBodyLimiter); ok && r.Body != nil && l.BodyLimit() > 0 {
				r.Body = http.MaxBytesReader(w, r.Body, l.BodyLimit())
			}
			result := chained(r, g.Decide(r))
			result.Write(w, r)
			if result.Allowed() {
				next.ServeHTTP(w, r.WithContext(approve(r, g, result)))
			}
		})
	}
}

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
