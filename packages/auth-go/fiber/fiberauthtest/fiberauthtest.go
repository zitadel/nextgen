// Package fiberauthtest logs a fake user into a Fiber application. Only tests
// import it.
package fiberauthtest

import (
	"github.com/gofiber/fiber/v3"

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
func (u ZitadelFakeUser) Middleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		c.SetContext(u.Context(c.Context()))
		return c.Next()
	}
}
