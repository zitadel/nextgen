// Package ginauth connects the Zitadel auth library to Gin. It only adapts the
// library: it checks no token, cookie or permission itself.
package ginauth

import (
	"bytes"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
)

// PrincipalKey is the key under which Require and Session store the caller and
// the session of a request with gin.Context.Set. CurrentPrincipal and
// CurrentSession read it first, so a handler can also read it with
// c.Get(PrincipalKey).
const PrincipalKey = "zitadel.principal"

// SessionKey is the key under which the session of a request is stored with
// gin.Context.Set. See PrincipalKey.
const SessionKey = "zitadel.session"

// Config changes how a middleware answers. The zero value is the default.
type Config struct {
	// Skipper skips the middleware for a request when it returns true. A skipped
	// guard checks nothing, so a guard with a Skipper is for routes that need no
	// check. A request that the guard does check is refused or passed as usual.
	Skipper func(c *gin.Context) bool
	// ErrorHandler answers a request that a guard refused. The error it receives
	// is a *guard.Refusal. The request is already aborted and the refusal is in
	// c.Errors, and the status, the headers and the cookies of the refusal are on
	// the response when it runs. The handler behind the guard never runs for a
	// refused request, whatever ErrorHandler does. If it writes no response, the
	// refusal's status is sent with no body. A nil ErrorHandler is
	// DefaultErrorHandler.
	ErrorHandler func(c *gin.Context, err error)
}

// Register adds the routes of the library and loads the session of every
// request on the routes that are added after it.
func Register(router gin.IRouter, a *auth.ZitadelAuth) {
	if a.Sessions() != nil {
		router.Use(Session(a))
	}
	routes := Routes(a)
	for _, pattern := range a.RoutePatterns() {
		if method, path, ok := strings.Cut(pattern, " "); ok {
			router.Handle(method, path, routes)
		} else {
			router.Any(pattern+"*path", routes)
		}
	}
}

// Routes serves the login, logout and proxy routes.
func Routes(a *auth.ZitadelAuth) gin.HandlerFunc {
	return gin.WrapH(a.Routes())
}

// Session loads the session of each request, renews it and writes its cookies.
// It panics without a session source, which is a mistake of the setup.
func Session(a *auth.ZitadelAuth) gin.HandlerFunc {
	return SessionWithConfig(a, Config{})
}

// SessionWithConfig is Session with a Config.
func SessionWithConfig(a *auth.ZitadelAuth, config Config) gin.HandlerFunc {
	m, err := a.SessionMiddleware()
	if err != nil {
		panic(err)
	}
	return adapt(config, m.Handler)
}

// Require applies one guard to a route. A guard with a body limit answers a
// larger body with 413 before the handler runs.
func Require(g guard.ZitadelGuard) gin.HandlerFunc {
	return RequireWithConfig(g, Config{})
}

// RequireWithConfig is Require with a Config.
func RequireWithConfig(g guard.ZitadelGuard, config Config) gin.HandlerFunc {
	return adapt(config, guard.Middleware(g))
}

// RequireRole lets through the callers that have the role in the active team of
// the caller, as Guards().Role does. It panics without a session source, which is
// a mistake of the setup.
func RequireRole(a *auth.ZitadelAuth, role identifier.ZitadelRole, opts ...guard.ZitadelGuardOption) gin.HandlerFunc {
	g, err := a.Guards().Role(role, opts...)
	if err != nil {
		panic(err)
	}
	return Require(g)
}

// RequireScope lets through the tokens that have every scope for the API at
// address. A refused token gets insufficient_scope in its challenge. It panics
// for an address that is not a valid API, which is a mistake of the setup.
func RequireScope(a *auth.ZitadelAuth, address identifier.ZitadelResourceURL, scopes ...identifier.ZitadelScope) gin.HandlerFunc {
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
func ResourceDocument(a *auth.ZitadelAuth, address identifier.ZitadelResourceURL, scopes ...identifier.ZitadelScope) gin.HandlerFunc {
	api, err := a.Resource(address, resource.WithScopes(scopes...))
	if err != nil {
		panic(err)
	}
	return gin.WrapH(api.Document())
}

// DefaultErrorHandler writes the answer of a refusal: its status, and for a
// problem response, its body. It leaves any other error alone.
func DefaultErrorHandler(c *gin.Context, err error) {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return
	}
	if len(refusal.Body) == 0 {
		c.AbortWithStatus(refusal.Status)
		return
	}
	if contentType := refusal.Header.Get("Content-Type"); contentType != "" {
		c.Header("Content-Type", contentType)
	}
	c.Status(refusal.Status)
	_, _ = c.Writer.Write(refusal.Body)
	c.Abort()
}

// adapt runs a net/http middleware as a Gin handler. The middleware writes into a
// recorder, so a refusal is not sent until the config has seen it, and the
// handler behind it runs only when the middleware passes the request on.
func adapt(config Config, middleware func(http.Handler) http.Handler) gin.HandlerFunc {
	handle := config.ErrorHandler
	if handle == nil {
		handle = DefaultErrorHandler
	}
	return func(c *gin.Context) {
		if config.Skipper != nil && config.Skipper(c) {
			c.Next()
			return
		}
		rec := newRecorder()
		var passed *http.Request
		slotCtx, lastRefusal := guard.CaptureRefusal(c.Request.Context())
		middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			passed = r
		})).ServeHTTP(rec, c.Request.WithContext(slotCtx))
		rec.refusal = lastRefusal()
		if passed == nil {
			answer(c, rec, handle)
			return
		}
		copyHeader(c, rec.header, "")
		c.Request = passed
		if p, ok := guard.PrincipalFrom(passed.Context()); ok {
			c.Set(PrincipalKey, p)
		}
		if s, ok := session.From(passed.Context()); ok {
			c.Set(SessionKey, s)
		}
		c.Next()
	}
}

// answer sends what a middleware wrote when it did not pass the request on. A
// redirect is sent as it is. A refusal is aborted, recorded in c.Errors and given
// to the error handler.
func answer(c *gin.Context, rec *recorder, handle func(*gin.Context, error)) {
	if rec.status < http.StatusBadRequest {
		copyHeader(c, rec.header, "")
		c.Status(rec.status)
		if rec.body.Len() > 0 {
			_, _ = c.Writer.Write(rec.body.Bytes())
		} else {
			c.Writer.WriteHeaderNow()
		}
		c.Abort()
		return
	}
	copyHeader(c, rec.header, "Content-Type")
	refusal := &guard.Refusal{Status: rec.status, Header: rec.header, Body: bytes.Clone(rec.body.Bytes())}
	if captured := rec.refusal; captured != nil {
		refusal.Code, refusal.ErrorName = captured.Code, captured.ErrorName
	}
	c.Abort()
	_ = c.Error(refusal)
	c.Status(refusal.Status)
	handle(c, refusal)
	if !c.Writer.Written() {
		c.Status(refusal.Status)
		c.Writer.WriteHeaderNow()
	}
}

// copyHeader adds the headers to the response of c. The skipped header is left
// out, so that the caller can set it itself.
func copyHeader(c *gin.Context, header http.Header, skip string) {
	out := c.Writer.Header()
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
func CurrentSession(c *gin.Context) (session.ZitadelUserSession, bool) {
	if s, ok := c.Get(SessionKey); ok {
		if value, ok := s.(session.ZitadelUserSession); ok {
			return value, true
		}
	}
	return session.From(c.Request.Context())
}

// CurrentPrincipal returns the caller that a guard or the session put into the
// request. It reads PrincipalKey, then the request context. It is zero without
// a caller.
func CurrentPrincipal(c *gin.Context) dialect.ZitadelPrincipal {
	if p, ok := c.Get(PrincipalKey); ok {
		if value, ok := p.(dialect.ZitadelPrincipal); ok {
			return value
		}
	}
	p, _ := guard.PrincipalFrom(c.Request.Context())
	return p
}
