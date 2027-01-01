// Package fiberauth connects the Zitadel auth library to Fiber. It only adapts
// the library: it checks no token, cookie or permission itself.
package fiberauth

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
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
	// is a *Refusal. The status, the headers and the cookies of the refusal are
	// already on the response when it runs, so the app's error handling keeps
	// them. The handler behind the guard never runs for a refused request,
	// whatever ErrorHandler returns. The status is set before it runs, so a nil
	// return without a body still sends the refusal's status. A nil
	// ErrorHandler is DefaultErrorHandler.
	ErrorHandler fiber.ErrorHandler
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
// response, its body. Without a body it returns a fiber.Error, so the app's
// error handler sends the status. Any other error is returned unchanged.
func DefaultErrorHandler(c fiber.Ctx, err error) error {
	refusal, ok := errors.AsType[*Refusal](err)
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
	return adapt(config, m.Handler, 0)
}

// Require applies one guard to a route. Fiber handlers read the body that the
// server has already buffered, so a guard with a body limit is enforced here: a
// larger body is answered with 413 before the handler runs.
func Require(g guard.ZitadelGuard) fiber.Handler {
	return RequireWithConfig(g, Config{})
}

// RequireWithConfig is Require with a Config.
func RequireWithConfig(g guard.ZitadelGuard, config Config) fiber.Handler {
	var limit int64
	if limited, ok := g.(guard.ZitadelBodyLimiter); ok {
		limit = limited.BodyLimit()
	}
	return adapt(config, guard.Middleware(g), limit)
}

// adapt runs a net/http middleware in front of a Fiber handler. The middleware
// writes into a recorder, so a refusal is not sent until the config has seen it,
// and the handler behind it runs only when the middleware passes the request on.
// A body limit above zero is checked after the middleware passes the request, on
// the body as it was read, and a larger body is answered with 413.
func adapt(config Config, middleware func(http.Handler) http.Handler, limit int64) fiber.Handler {
	handle := config.ErrorHandler
	if handle == nil {
		handle = DefaultErrorHandler
	}
	return func(c fiber.Ctx) error {
		if config.Next != nil && config.Next(c) {
			return c.Next()
		}
		r, err := adaptor.ConvertRequest(c, true)
		if err != nil {
			return err
		}
		rec := newRecorder()
		var passed *http.Request
		middleware(http.HandlerFunc(func(_ http.ResponseWriter, next *http.Request) {
			passed = next
		})).ServeHTTP(rec, r)
		if passed == nil {
			return answer(c, rec, handle)
		}
		copyHeader(c, rec.header, "")
		if err := readWithin(passed, limit); err != nil {
			return err
		}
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

// readWithin reads the body of a request that a guard passed, when the guard has
// a body limit. A body over the limit is 413. Any other read error is returned
// as it is, so the app's error handler decides its status.
func readWithin(r *http.Request, limit int64) error {
	if limit <= 0 || r.Body == nil {
		return nil
	}
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			return fiber.NewError(http.StatusRequestEntityTooLarge, http.StatusText(http.StatusRequestEntityTooLarge))
		}
		return err
	}
	return nil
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
	return handle(c, &Refusal{Status: rec.status, Header: rec.header, Body: bytes.Clone(rec.body.Bytes())})
}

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
