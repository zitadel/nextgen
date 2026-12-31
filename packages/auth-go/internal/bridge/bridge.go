// Package bridge gives one package of the library access to what another one
// keeps from users. The owning package sets each function when it is loaded.
package bridge

import (
	"context"
	"net/http"
	"net/netip"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
)

// SessionsHost takes a *session.ZitadelSessions and gives the public host of the
// request in the hosted mode.
var SessionsHost func(sessions any, r *http.Request) (host string, hosted bool)

// ForeignSession takes a session.ZitadelUserSession and a
// *session.ZitadelSessions, and says whether another instance opened the session.
var ForeignSession func(userSession, sessions any) bool

// HostedSession is what the proxy and the logout need of a hosted session.
type HostedSession interface {
	ProjectID() identifier.ZitadelProjectID
	ProjectSecret() credential.ZitadelSecret
	Timeout() time.Duration
	TrustsForwardedHeaders() bool
	Origin(r *http.Request) (scheme, host string)
	Cookies(r *http.Request) (own, shared string)
	Cookie(r *http.Request, name, value string, maxAge int) *http.Cookie
	Copy(r *http.Request, token string, status int, body []byte) *http.Cookie
	Retire(ctx context.Context, token string, signOut bool) bool
	SignOut(r *http.Request) []*http.Cookie
	// Me takes a session.ZitadelUserSession and gives a *session.ZitadelMe,
	// which this package cannot name.
	Me(userSession any) (me any, found bool)
}

// Auth is what packages built on a ZitadelAuth need of it.
type Auth struct {
	Credential   credential.ZitadelCredential
	PrivateHosts []netip.Prefix
	Services     port.ZitadelServices
	Decider      permission.ZitadelDecider
}

var (
	// Hosted is set by package session for a *ZitadelHostedSession.
	Hosted func(hosted any) HostedSession
	// OwnMiddleware is set by package middleware and gives a
	// *middleware.ZitadelSessionMiddleware its instance.
	OwnMiddleware func(middleware, owner any)
	// GuardsOwner is set by package guard for a *guard.ZitadelGuards.
	GuardsOwner func(guards any) any
	// OwnResource is set by package resource and gives a
	// *resource.ZitadelProtectedResource its instance.
	OwnResource func(resource, owner any)
	// ResourceOwner is set by package resource and reads the instance from the
	// guard of a resource.
	ResourceOwner func(guard any) any
	// ResourceDecider is set by package resource and gives a
	// *resource.ZitadelProtectedResource the decider of its application.
	ResourceDecider func(resource, decider any)
	// Internals is set by the root package for a *ZitadelAuth.
	Internals func(auth any) Auth
)
