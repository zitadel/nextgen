package login

import (
	"net/http"
	"time"

	"go.zitadel.com/auth/credential"
)

// The names that the tests of this package use and that users cannot reach.

type (
	ZitadelAttemptCookie = attemptCookie
	ZitadelLoginAttempt  = loginAttempt
)

func NewAttemptCookie(sealer credential.ZitadelSealer, clock func() time.Time, insecure bool) (*attemptCookie, error) {
	return &attemptCookie{sealer: sealer, clock: clock, secure: !insecure}, nil
}

func (c *attemptCookie) Read(cookies []*http.Cookie) []loginAttempt { return c.read(cookies) }

func (c *attemptCookie) Write(list []loginAttempt) (*http.Cookie, error) { return c.write(list) }
