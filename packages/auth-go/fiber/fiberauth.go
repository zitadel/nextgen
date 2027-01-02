// Package fiberauth connects the Zitadel auth library to Fiber. It only adapts
// the library: it checks no token, cookie or permission itself.
package fiberauth

import (
	"bytes"
	"errors"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
)

// PrincipalKey is the key under which Require and Session store the caller and
// the session of a request in c.Locals. CurrentPrincipal and CurrentSession read
// it first, so a handler can also read it with c.Locals(PrincipalKey).
const PrincipalKey = "zitadel.principal"

// SessionKey is the key under which the session of a request is stored in
// c.Locals. See PrincipalKey.
const SessionKey = "zitadel.session"

// Config changes how a middleware answers. The zero value is the default.
type Config struct {
	// Next skips the middleware for a request when it returns true. A skipped
	// guard checks nothing, so a guard with Next is for routes that need no
	// check. A request that the guard does check is refused or passed as usual.
	Next func(c fiber.Ctx) bool
	// ErrorHandler answers a request that a guard refused. The error it receives
	// is a *guard.Refusal. The status, the headers and the cookies of the refusal are
	// already on the response when it runs, so the app's error handling keeps
	// them. The handler behind the guard never runs for a refused request,
	// whatever ErrorHandler returns. The status is set before it runs, so a nil
	// return without a body still sends the refusal's status. A nil
	// ErrorHandler is DefaultErrorHandler.
	ErrorHandler fiber.ErrorHandler
}

// RequireRole lets through the callers that have the role in the active team of
// the caller, as Guards().Role does. It panics without a session source, which is
// a mistake of the setup.
func RequireRole(a *auth.ZitadelAuth, role identifier.ZitadelRole, opts ...guard.ZitadelGuardOption) fiber.Handler {
	g, err := a.Guards().Role(role, opts...)
	if err != nil {
		panic(err)
	}
	return Require(g)
}

// RequireScope lets through the tokens that have every scope for the API at
// address. A refused token gets insufficient_scope in its challenge. It panics
// for an address that is not a valid API, which is a mistake of the setup.
func RequireScope(a *auth.ZitadelAuth, address identifier.ZitadelResourceURL, scopes ...identifier.ZitadelScope) fiber.Handler {
	api, err := a.Resource(address, resource.WithScopes(scopes...))
	if err != nil {
		panic(err)
	}
	return Require(api.Guard())
}

// ResourceDocument serves the RFC 9728 metadata of the API at address, the document
// that the challenge of RequireScope names. Mount it at the path of
// a.Resource(address).MetadataURL(), the way the core example does. It panics for
// an address that is not a valid API, which is a mistake of the setup.
func ResourceDocument(a *auth.ZitadelAuth, address identifier.ZitadelResourceURL, scopes ...identifier.ZitadelScope) fiber.Handler {
	api, err := a.Resource(address, resource.WithScopes(scopes...))
	if err != nil {
		panic(err)
	}
	return adaptor.HTTPHandler(api.Document())
}

// DefaultErrorHandler sends a refusal with its status and, for a problem
// response, its body. Without a body it returns a fiber.Error, so the app's
// error handler sends the status. Any other error is returned unchanged.
func DefaultErrorHandler(c fiber.Ctx, err error) error {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return err
	}
	if len(refusal.Body) == 0 {
		return fiber.NewError(refusal.Status, http.StatusText(refusal.Status))
	}
	if contentType := refusal.Header.Get("Content-Type"); contentType != "" {
		c.Set("Content-Type", contentType)
	}
	return c.Status(refusal.Status).Send(refusal.Body)
}

// Register adds the routes of the library and loads the session of every
// request on the routes that are added after it.
func Register(router fiber.Router, a *auth.ZitadelAuth) {
	if a.Sessions() != nil {
		router.Use(Session(a))
	}
	routes := Routes(a)
	for _, pattern := range a.RoutePatterns() {
		if method, path, ok := strings.Cut(pattern, " "); ok {
			router.Add([]string{method}, path, routes)
		} else {
			router.All(pattern+"*", routes)
		}
	}
}

// Routes serves the login, logout and proxy routes.
func Routes(a *auth.ZitadelAuth) fiber.Handler {
	return adaptor.HTTPHandler(a.Routes())
}

// Session loads the session of each request, renews it and writes its cookies.
// It panics without a session source, which is a mistake of the setup.
func Session(a *auth.ZitadelAuth) fiber.Handler {
	return SessionWithConfig(a, Config{})
}

// SessionWithConfig is Session with a Config.
func SessionWithConfig(a *auth.ZitadelAuth, config Config) fiber.Handler {
	m, err := a.SessionMiddleware()
	if err != nil {
		panic(err)
	}
	return adapt(config, 0, m.Handler)
}

// Require applies one guard to a route. A guard with a body limit answers a
// larger body with 413 before the handler runs. A body with a Content-Encoding
// is answered with 415 on such a route: Fiber decodes it in c.Body(), so the
// limit could not hold for the bytes the handler reads.
func Require(g guard.ZitadelGuard) fiber.Handler {
	return RequireWithConfig(g, Config{})
}

// RequireWithConfig is Require with a Config.
func RequireWithConfig(g guard.ZitadelGuard, config Config) fiber.Handler {
	var limit int64
	if l, ok := g.(guard.ZitadelBodyLimiter); ok {
		limit = max(l.BodyLimit(), 0)
	}
	return adapt(config, limit, guard.Middleware(g))
}

// adapt runs a net/http middleware in front of a Fiber handler. The middleware
// writes into a recorder, so a refusal is not sent until the config has seen it,
// and the handler behind it runs only when the middleware passes the request on.
// A positive limit refuses an encoded body, because Fiber's c.Body() decodes it
// and the limit applies to the bytes the middleware reads, not to the decoded ones.
func adapt(config Config, limit int64, middleware func(http.Handler) http.Handler) fiber.Handler {
	handle := config.ErrorHandler
	if handle == nil {
		handle = DefaultErrorHandler
	}
	return func(c fiber.Ctx) error {
		if config.Next != nil && config.Next(c) {
			return c.Next()
		}
		if limit > 0 && c.Get("Content-Encoding") != "" {
			rec := newRecorder()
			rec.WriteHeader(http.StatusUnsupportedMediaType)
			return answer(c, rec, handle)
		}
		r, err := adaptor.ConvertRequest(c, true)
		if err != nil {
			return err
		}
		rec := newRecorder()
		var passed *http.Request
		slotCtx, lastRefusal := guard.CaptureRefusal(r.Context())
		middleware(http.HandlerFunc(func(_ http.ResponseWriter, next *http.Request) {
			passed = next
		})).ServeHTTP(rec, r.WithContext(slotCtx))
		rec.refusal = lastRefusal()
		if passed == nil {
			return answer(c, rec, handle)
		}
		copyHeader(c, rec.header, "")
		ctx := passed.Context()
		c.SetContext(ctx)
		if p, ok := guard.PrincipalFrom(ctx); ok {
			c.Locals(PrincipalKey, p)
		}
		if s, ok := session.From(ctx); ok {
			c.Locals(SessionKey, s)
		}
		return c.Next()
	}
}

// answer sends what a middleware wrote when it did not pass the request on. A
// redirect is sent as it is. A refusal goes to the error handler.
func answer(c fiber.Ctx, rec *recorder, handle fiber.ErrorHandler) error {
	if rec.status < http.StatusBadRequest {
		copyHeader(c, rec.header, "")
		c.Status(rec.status)
		return c.Send(rec.body.Bytes())
	}
	copyHeader(c, rec.header, "Content-Type")
	c.Status(rec.status)
	out := &guard.Refusal{Status: rec.status, Header: rec.header, Body: bytes.Clone(rec.body.Bytes())}
	if captured := rec.refusal; captured != nil {
		out.Code, out.ErrorName = captured.Code, captured.ErrorName
	}
	return handle(refused{c}, out)
}

// refused is the context that an ErrorHandler gets for a refusal. Its Next does
// nothing, so that no handler behind the guard can run for a refused request.
type refused struct {
	fiber.Ctx
}

// Next does nothing: the handler behind the guard never runs for a refusal.
func (refused) Next() error { return nil }

// copyHeader adds the headers to the response of c. The skipped header is left
// out, so that the caller can set it itself.
func copyHeader(c fiber.Ctx, header http.Header, skip string) {
	for name, values := range header {
		if name == skip {
			continue
		}
		for _, value := range values {
			c.Response().Header.Add(name, value)
		}
	}
}

// recorder keeps what a middleware writes, so that the adapter decides what to
// send. Without a WriteHeader a status of 500 stays: a middleware that neither
// passes a request on nor writes an answer has failed.
type recorder struct {
	header http.Header
	status int
	wrote  bool
	body   bytes.Buffer
	// refusal is the refusal of the guard, when the guard refused the request.
	refusal *guard.Refusal
}

func newRecorder() *recorder {
	return &recorder{header: http.Header{}, status: http.StatusInternalServerError}
}

// Header returns the headers that the answer will carry.
func (r *recorder) Header() http.Header { return r.header }

// WriteHeader records the status of the first call.
func (r *recorder) WriteHeader(status int) {
	if !r.wrote {
		r.status, r.wrote = status, true
	}
}

// Write records the body, with a status of 200 unless one was written first.
func (r *recorder) Write(p []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	return r.body.Write(p)
}

// CurrentSession returns the session of the request. It reads SessionKey, then
// the request context.
func CurrentSession(c fiber.Ctx) (session.ZitadelUserSession, bool) {
	if s, ok := c.Locals(SessionKey).(session.ZitadelUserSession); ok {
		return s, true
	}
	return session.From(c.Context())
}

// CurrentPrincipal returns the caller that a guard or the session put into the
// request. It reads PrincipalKey, then the request context. It is zero without
// a caller.
func CurrentPrincipal(c fiber.Ctx) dialect.ZitadelPrincipal {
	if p, ok := c.Locals(PrincipalKey).(dialect.ZitadelPrincipal); ok {
		return p
	}
	p, _ := guard.PrincipalFrom(c.Context())
	return p
}
