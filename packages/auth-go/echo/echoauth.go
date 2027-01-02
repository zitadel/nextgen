// Package echoauth connects the Zitadel auth library to Echo. It only adapts the
// library: it checks no token, cookie or permission itself.
package echoauth

import (
	"bytes"
	"errors"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
)

// PrincipalKey is the key under which Require and Session store the caller and
// the session of a request with echo.Context.Set. CurrentPrincipal and
// CurrentSession read it first, so a handler can also read it with
// c.Get(PrincipalKey).
const PrincipalKey = "zitadel.principal"

// SessionKey is the key under which the session of a request is stored with
// echo.Context.Set. See PrincipalKey.
const SessionKey = "zitadel.session"

// Config changes how a middleware answers. The zero value is the default.
type Config struct {
	// Skipper skips the middleware for a request when it returns true. A skipped
	// guard checks nothing, so a guard with a Skipper is for routes that need no
	// check. A request that the guard does check is refused or passed as usual.
	Skipper func(c *echo.Context) bool
	// ErrorHandler answers a request that a guard refused. The error it receives
	// is a *guard.Refusal. The status, the headers and the cookies of the refusal are
	// already on the response when it runs, so the app's error handling keeps
	// them. The handler behind the guard never runs for a refused request,
	// whatever ErrorHandler returns. If it returns nil without writing a response,
	// the refusal's status is sent with no body. A nil ErrorHandler is
	// DefaultErrorHandler.
	ErrorHandler func(c *echo.Context, err error) error
}

// RequireRole lets through the callers that have the role in the active team of
// the caller, as Guards().Role does. It panics without a session source, which is
// a mistake of the setup.
func RequireRole(a *auth.ZitadelAuth, role identifier.ZitadelRole, opts ...guard.ZitadelGuardOption) echo.MiddlewareFunc {
	g, err := a.Guards().Role(role, opts...)
	if err != nil {
		panic(err)
	}
	return Require(g)
}

// RequireScope lets through the tokens that have every scope for the API at
// address. A refused token gets insufficient_scope in its challenge. It panics
// for an address that is not a valid API, which is a mistake of the setup.
func RequireScope(a *auth.ZitadelAuth, address identifier.ZitadelResourceURL, scopes ...identifier.ZitadelScope) echo.MiddlewareFunc {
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
func ResourceDocument(a *auth.ZitadelAuth, address identifier.ZitadelResourceURL, scopes ...identifier.ZitadelScope) echo.HandlerFunc {
	api, err := a.Resource(address, resource.WithScopes(scopes...))
	if err != nil {
		panic(err)
	}
	return echo.WrapHandler(api.Document())
}

// DefaultErrorHandler sends a refusal with its status and, for a problem
// response, its body. Without a body it returns an echo.HTTPError, so the app's
// HTTP error handler sends the status. Any other error is returned unchanged.
func DefaultErrorHandler(c *echo.Context, err error) error {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return err
	}
	if len(refusal.Body) == 0 {
		return echo.NewHTTPError(refusal.Status, http.StatusText(refusal.Status))
	}
	if contentType := refusal.Header.Get("Content-Type"); contentType != "" {
		c.Response().Header().Set("Content-Type", contentType)
	}
	c.Response().WriteHeader(refusal.Status)
	_, err = c.Response().Write(refusal.Body)
	return err
}

// Register adds the routes of the library and loads the session of every
// request. Echo applies the middleware of Use to every route of the application,
// the routes that are added before Register too, unlike Gin and Fiber, which
// apply it to the routes that come after. The session only loads and renews,
// so those routes get the same session. Call it before you add your routes.
func Register(e *echo.Echo, a *auth.ZitadelAuth) {
	if a.Sessions() != nil {
		e.Use(Session(a))
	}
	routes := Routes(a)
	for _, pattern := range a.RoutePatterns() {
		if method, path, ok := strings.Cut(pattern, " "); ok {
			e.Add(method, path, routes)
		} else {
			e.Any(pattern+"*", routes)
		}
	}
}

// Routes serves the login, logout and proxy routes.
func Routes(a *auth.ZitadelAuth) echo.HandlerFunc {
	return echo.WrapHandler(a.Routes())
}

// Session loads the session of each request, renews it and writes its cookies.
// It panics without a session source, which is a mistake of the setup.
func Session(a *auth.ZitadelAuth) echo.MiddlewareFunc {
	return SessionWithConfig(a, Config{})
}

// SessionWithConfig is Session with a Config.
func SessionWithConfig(a *auth.ZitadelAuth, config Config) echo.MiddlewareFunc {
	m, err := a.SessionMiddleware()
	if err != nil {
		panic(err)
	}
	return adapt(config, m.Handler)
}

// Require applies one guard to a route. A guard with a body limit answers a
// larger body with 413 before the handler runs.
func Require(g guard.ZitadelGuard) echo.MiddlewareFunc {
	return RequireWithConfig(g, Config{})
}

// RequireWithConfig is Require with a Config.
func RequireWithConfig(g guard.ZitadelGuard, config Config) echo.MiddlewareFunc {
	return adapt(config, guard.Middleware(g))
}

// adapt runs a net/http middleware as an Echo middleware. The middleware writes
// into a recorder, so a refusal is not sent until the config has seen it, and the
// handler behind it runs only when the middleware passes the request on.
func adapt(config Config, middleware func(http.Handler) http.Handler) echo.MiddlewareFunc {
	handle := config.ErrorHandler
	if handle == nil {
		handle = DefaultErrorHandler
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if config.Skipper != nil && config.Skipper(c) {
				return next(c)
			}
			rec := newRecorder()
			var passed *http.Request
			slotCtx, lastRefusal := guard.CaptureRefusal(c.Request().Context())
			middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				passed = r
			})).ServeHTTP(rec, c.Request().WithContext(slotCtx))
			rec.refusal = lastRefusal()
			if passed == nil {
				return answer(c, rec, handle)
			}
			copyHeader(c, rec.header, "")
			c.SetRequest(passed)
			if p, ok := guard.PrincipalFrom(passed.Context()); ok {
				c.Set(PrincipalKey, p)
			}
			if s, ok := session.From(passed.Context()); ok {
				c.Set(SessionKey, s)
			}
			return next(c)
		}
	}
}

// answer sends what a middleware wrote when it did not pass the request on. A
// redirect is sent as it is. A refusal goes to the error handler.
func answer(c *echo.Context, rec *recorder, handle func(*echo.Context, error) error) error {
	if rec.status < http.StatusBadRequest {
		copyHeader(c, rec.header, "")
		c.Response().WriteHeader(rec.status)
		if rec.body.Len() == 0 {
			return nil
		}
		_, err := c.Response().Write(rec.body.Bytes())
		return err
	}
	copyHeader(c, rec.header, "Content-Type")
	if r, ok := c.Response().(*echo.Response); ok {
		r.Status = rec.status
	}
	out := &guard.Refusal{Status: rec.status, Header: rec.header, Body: bytes.Clone(rec.body.Bytes())}
	if captured := rec.refusal; captured != nil {
		out.Code, out.ErrorName = captured.Code, captured.ErrorName
	}
	err := handle(c, out)
	if err != nil {
		return err
	}
	if r, ok := c.Response().(*echo.Response); ok && !r.Committed {
		return c.NoContent(rec.status)
	}
	return nil
}

// copyHeader adds the headers to the response of c. The skipped header is left
// out, so that the caller can set it itself.
func copyHeader(c *echo.Context, header http.Header, skip string) {
	out := c.Response().Header()
	for name, values := range header {
		if name == skip {
			continue
		}
		for _, value := range values {
			out.Add(name, value)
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
func CurrentSession(c *echo.Context) (session.ZitadelUserSession, bool) {
	if s, ok := c.Get(SessionKey).(session.ZitadelUserSession); ok {
		return s, true
	}
	return session.From(c.Request().Context())
}

// CurrentPrincipal returns the caller that a guard or the session put into the
// request. It reads PrincipalKey, then the request context. It is zero without
// a caller.
func CurrentPrincipal(c *echo.Context) dialect.ZitadelPrincipal {
	if p, ok := c.Get(PrincipalKey).(dialect.ZitadelPrincipal); ok {
		return p
	}
	p, _ := guard.PrincipalFrom(c.Request().Context())
	return p
}
