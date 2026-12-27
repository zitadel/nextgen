// Package ginauthtest logs a fake user into a Gin application. Only tests
// import it.
package ginauthtest

import (
	"github.com/gin-gonic/gin"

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
func (u ZitadelFakeUser) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(u.Context(c.Request.Context()))
		c.Next()
	}
}
