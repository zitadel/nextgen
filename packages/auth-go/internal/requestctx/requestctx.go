// Package requestctx holds the context keys of the session and the principal of
// a request. It imports nothing of the library.
package requestctx

import (
	"context"
	"net/http"
	"strings"
)

type key int

const (
	sessionKey key = iota
	principalKey
	checkedKey
	approvedKey
	sessionUserKey
)

type checked struct {
	owner any
	err   error
}

// WithChecked notes that owner asked for the hosted session of the request, so
// that its guards do not ask again. err says that nothing was decided.
func WithChecked(ctx context.Context, owner any, err error) context.Context {
	return context.WithValue(ctx, checkedKey, checked{owner, err})
}

// Checked returns what WithChecked noted for owner.
func Checked(ctx context.Context, owner any) (ok bool, err error) {
	c, ok := ctx.Value(checkedKey).(checked)
	if !ok || c.owner != owner {
		return false, nil
	}
	return true, c.err
}

// WithSession puts the session into the context.
func WithSession(ctx context.Context, s any) context.Context {
	return context.WithValue(ctx, sessionKey, s)
}

// Session returns the session of the context.
func Session(ctx context.Context) any { return ctx.Value(sessionKey) }

// WithPrincipal puts the principal into the context.
func WithPrincipal(ctx context.Context, p any) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// Principal returns the principal of the context.
func Principal(ctx context.Context) any { return ctx.Value(principalKey) }

// Approval is the caller that guards approved for one request.
type Approval struct {
	Principal any
	// Owners are the instances of the guards that approved the caller.
	Owners []any
	// Request is the credentials of the request, or empty for any request.
	Request string
}

// Credentials gives the parts of a request that name its caller.
func Credentials(r *http.Request) string {
	var out strings.Builder
	out.WriteString(r.Method)
	for _, name := range []string{"Authorization", "Cookie", "Signature"} {
		out.WriteString("\n" + strings.Join(r.Header.Values(name), "\n"))
	}
	return out.String()
}

// WithApproved notes what guards approved.
func WithApproved(ctx context.Context, a Approval) context.Context {
	return context.WithValue(ctx, approvedKey, a)
}

// Approved returns what guards approved for the request.
func Approved(ctx context.Context, r *http.Request) (Approval, bool) {
	a, ok := ctx.Value(approvedKey).(Approval)
	if !ok || (a.Request != "" && a.Request != Credentials(r)) {
		return Approval{}, false
	}
	return a, true
}

// sessionUser is the caller of a session that has no principal.
type sessionUser struct{ user, request string }

// WithSessionUser notes the user of a session that has no principal.
func WithSessionUser(ctx context.Context, r *http.Request, user string) context.Context {
	return context.WithValue(ctx, sessionUserKey, sessionUser{user, Credentials(r)})
}

// SessionUser returns what WithSessionUser noted for the request, or an empty
// string.
func SessionUser(ctx context.Context, r *http.Request) string {
	u, ok := ctx.Value(sessionUserKey).(sessionUser)
	if !ok || u.request != Credentials(r) {
		return ""
	}
	return u.user
}

// WithTeam takes a dialect.ZitadelPrincipal and gives it with another active
// team. The dialect package sets it.
var WithTeam func(principal any, team string) any

// SameCaller takes two dialect.ZitadelPrincipal values and reports whether every
// check of one gives the same answer for the other. The dialect package sets it.
var SameCaller func(one, other any) bool
