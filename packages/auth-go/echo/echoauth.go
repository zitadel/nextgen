// Package echoauth connects the Zitadel auth library to Echo. It only adapts the
// library: it checks no token, cookie or permission itself.
package echoauth

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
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
	// is a *Refusal. The status, the headers and the cookies of the refusal are
	// already on the response when it runs, so the app's error handling keeps
	// them. The handler behind the guard never runs for a refused request,
	// whatever ErrorHandler returns. If it returns nil without writing a response,
	// the refusal's status is sent with no body. A nil ErrorHandler is
	// DefaultErrorHandler.
	ErrorHandler func(c *echo.Context, err error) error
}

// Refusal is the answer that a guard gave to a request it refused. It is the
// error that Config.ErrorHandler receives.
type Refusal struct {
	// Status is the HTTP status code of the refusal.
	Status int
	// Header holds the headers of the refusal, such as WWW-Authenticate and
	// Set-Cookie. The headers are already on the response, except Content-Type,
	// which DefaultErrorHandler sets only when it writes Body.
	Header http.Header
	// Body is the body of a problem response. It is empty otherwise.
	Body []byte
}

// Error returns the status text of the refusal.
func (r *Refusal) Error() string { return http.StatusText(r.Status) }

// DefaultErrorHandler sends a refusal with its status and, for a problem
// response, its body. Without a body it returns an echo.HTTPError, so the app's
// HTTP error handler sends the status. Any other error is returned unchanged.
func DefaultErrorHandler(c *echo.Context, err error) error {
	refusal, ok := errors.AsType[*Refusal](err)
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
	return adapt(config, m.Handler, 0)
}

// Require applies one guard to a route. A guard with a body limit answers a
// larger body with 413 before the handler runs.
func Require(g guard.ZitadelGuard) echo.MiddlewareFunc {
	return RequireWithConfig(g, Config{})
}

// RequireWithConfig is Require with a Config.
func RequireWithConfig(g guard.ZitadelGuard, config Config) echo.MiddlewareFunc {
	var limit int64
	if limited, ok := g.(guard.ZitadelBodyLimiter); ok {
		limit = limited.BodyLimit()
	}
	return adapt(config, guard.Middleware(g), limit)
}

// adapt runs a net/http middleware as an Echo middleware. The middleware writes
// into a recorder, so a refusal is not sent until the config has seen it, and the
// handler behind it runs only when the middleware passes the request on. A body
// limit above zero is checked after the middleware passes the request, and the
// body is kept so that the handler can read it again.
func adapt(config Config, middleware func(http.Handler) http.Handler, limit int64) echo.MiddlewareFunc {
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
			middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				passed = r
			})).ServeHTTP(rec, c.Request())
			if passed == nil {
				return answer(c, rec, handle)
			}
			copyHeader(c, rec.header, "")
			if err := bufferWithin(passed, limit); err != nil {
				return err
			}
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

// bufferWithin reads the body of a request that a guard passed, when the guard
// has a body limit, and puts it back so the handler reads the same bytes. A body
// over the limit is 413. Any other read error is returned as it is.
func bufferWithin(r *http.Request, limit int64) error {
	if limit <= 0 || r.Body == nil {
		return nil
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			return echo.NewHTTPError(http.StatusRequestEntityTooLarge, http.StatusText(http.StatusRequestEntityTooLarge))
		}
		return err
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	return nil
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
	err := handle(c, &Refusal{Status: rec.status, Header: rec.header, Body: bytes.Clone(rec.body.Bytes())})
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
