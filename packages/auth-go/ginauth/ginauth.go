// Package ginauth connects the Zitadel auth library to Gin. It only adapts the
// library: it checks no token, cookie or permission itself.
package ginauth

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/session"
)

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

// adapt runs a net/http middleware as a Gin handler.
func adapt(middleware func(http.Handler) http.Handler) gin.HandlerFunc {
	return func(c *gin.Context) {
		passed := false
		middleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			passed = true
			c.Request = r
			c.Next()
		})).ServeHTTP(c.Writer, c.Request)
		if !passed {
			c.Abort()
		}
	}
}

// Session loads the session of each request, renews it and writes its cookies.
// It panics without a session source, which is a mistake of the setup.
func Session(a *auth.ZitadelAuth) gin.HandlerFunc {
	m, err := a.SessionMiddleware()
	if err != nil {
		panic(err)
	}
	return adapt(m.Handler)
}

// Require applies one guard to a route.
func Require(g guard.ZitadelGuard) gin.HandlerFunc {
	return adapt(guard.Middleware(g))
}

// CurrentSession returns the session of the request.
func CurrentSession(c *gin.Context) (session.ZitadelUserSession, bool) {
	return session.From(c.Request.Context())
}

// CurrentPrincipal returns the caller that a guard or the session put into the
// request. It is zero without one.
func CurrentPrincipal(c *gin.Context) dialect.ZitadelPrincipal {
	p, _ := guard.PrincipalFrom(c.Request.Context())
	return p
}
