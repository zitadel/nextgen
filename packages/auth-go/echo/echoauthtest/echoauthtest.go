// Package echoauthtest logs a fake user into an Echo application. Only tests
// import it.
package echoauthtest

import (
	"github.com/labstack/echo/v5"

	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/testkit"
)

// ZitadelFakeUser is a logged-in user of a test.
type ZitadelFakeUser struct{ testkit.ZitadelFakeUser }

// NewFakeUser returns a user with the roles, scopes and team of the options.
func NewFakeUser(id identifier.ZitadelUserID, opts ...testkit.ZitadelFakeUserOption) ZitadelFakeUser {
	return ZitadelFakeUser{testkit.NewFakeUser(id, opts...)}
}

// Middleware gives every request the session of the user.
func (u ZitadelFakeUser) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.SetRequest(c.Request().WithContext(u.Context(c.Request().Context())))
			return next(c)
		}
	}
}
